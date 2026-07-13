package handler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestGitHubIssueIntakeSchemaRejectsCrossWorkspaceRelationships(t *testing.T) {
	ctx := context.Background()
	fixture := newGitHubIssueIntakeFixture(t)

	foreignWorkspaceID := createGitHubIssueIntakeWorkspace(t, ctx, fixture.label("foreign-workspace"))
	foreignInstallationID := fixture.installationID + 1
	t.Cleanup(func() {
		cleanupGitHubIssueIntakeInstallation(t, fixture.installationID, foreignInstallationID)
		cleanupGitHubIssueIntakeWorkspace(t, foreignWorkspaceID)
	})

	createGitHubIssueIntakeInstallation(t, ctx, testWorkspaceID, fixture.installationID, fixture.label("home-installation"))
	createGitHubIssueIntakeInstallation(t, ctx, foreignWorkspaceID, foreignInstallationID, fixture.label("foreign-installation"))

	homeWorkItemID := createGitHubIssueIntakeWorkItem(t, ctx, testWorkspaceID, fixture.installationID, fixture.label("home-work-item"))
	foreignWorkItemID := createGitHubIssueIntakeWorkItem(t, ctx, foreignWorkspaceID, foreignInstallationID, fixture.label("foreign-work-item"))
	createGitHubIssueIntakeRun(t, ctx, testWorkspaceID, homeWorkItemID, fixture.label("home-run"), "failed")
	foreignRunID := createGitHubIssueIntakeRun(t, ctx, foreignWorkspaceID, foreignWorkItemID, fixture.label("foreign-run"), "failed")

	_, err := testPool.Exec(ctx, `
		INSERT INTO github_work_item (
			workspace_id, installation_id, repository_id, repo_owner, repo_name,
			issue_node_id, issue_number, title, body, state, html_url,
			author_login, labels, assignees, source_updated_at, last_delivery_id
		) VALUES (
			$1, $2, $3, 'acme', 'widget', $4, 1, 'Invalid work item', '', 'open',
			'https://github.com/acme/widget/issues/1', 'octocat', '[]'::jsonb,
			'[]'::jsonb, now(), $5
		)
	`, foreignWorkspaceID, fixture.installationID, fixture.installationID+100, fixture.label("invalid-work-item"), fixture.label("invalid-work-item-delivery"))
	requirePgConstraint(t, err, "23503", "github_work_item_installation_workspace_fkey")

	_, err = testPool.Exec(ctx, `
		INSERT INTO github_webhook_delivery (
			workspace_id, installation_id, delivery_id, event_type, action, sender_login
		) VALUES ($1, $2, $3, 'issues', 'opened', 'octocat')
	`, foreignWorkspaceID, fixture.installationID, fixture.label("invalid-delivery"))
	requirePgConstraint(t, err, "23503", "github_webhook_delivery_installation_workspace_fkey")

	_, err = testPool.Exec(ctx, `
		INSERT INTO agent_run (
			workspace_id, github_work_item_id, principal_user_id,
			title, status, source, work_packet
		) VALUES ($1, $2, $3, $4, 'failed', 'github_issue', '{}'::jsonb)
	`, foreignWorkspaceID, homeWorkItemID, testUserID, fixture.label("invalid-run"))
	requirePgConstraint(t, err, "23503", "agent_run_github_work_item_workspace_fkey")

	homeDeliveryID := createGitHubIssueIntakeDelivery(t, ctx, testWorkspaceID, fixture.installationID, fixture.label("invalid-delivery-work-item"))
	_, err = testPool.Exec(ctx, `
		UPDATE github_webhook_delivery
		SET status = 'processed', work_item_id = $2
		WHERE id = $1
	`, homeDeliveryID, foreignWorkItemID)
	requirePgConstraint(t, err, "23503", "github_webhook_delivery_work_item_workspace_fkey")

	homeDeliveryID = createGitHubIssueIntakeDelivery(t, ctx, testWorkspaceID, fixture.installationID, fixture.label("invalid-delivery-run"))
	_, err = testPool.Exec(ctx, `
		UPDATE github_webhook_delivery
		SET status = 'processed', run_id = $2
		WHERE id = $1
	`, homeDeliveryID, foreignRunID)
	requirePgConstraint(t, err, "23503", "github_webhook_delivery_run_workspace_fkey")
}

func TestGitHubIssueIntakeSchemaAllowsOnlyOneActiveRun(t *testing.T) {
	ctx := context.Background()
	fixture := newGitHubIssueIntakeFixture(t)
	t.Cleanup(func() {
		cleanupGitHubIssueIntakeInstallation(t, fixture.installationID)
	})

	createGitHubIssueIntakeInstallation(t, ctx, testWorkspaceID, fixture.installationID, fixture.label("active-installation"))
	workItemID := createGitHubIssueIntakeWorkItem(t, ctx, testWorkspaceID, fixture.installationID, fixture.label("active-work-item"))
	firstRunID := createGitHubIssueIntakeRun(t, ctx, testWorkspaceID, workItemID, fixture.label("first-run"), "queued")

	for _, status := range []string{"queued", "preparing", "running", "validating", "reviewing", "publishing"} {
		t.Run(status, func(t *testing.T) {
			_, err := testPool.Exec(ctx, `
				INSERT INTO agent_run (
					workspace_id, github_work_item_id, principal_user_id,
					title, status, source, work_packet
				) VALUES ($1, $2, $3, $4, $5, 'github_issue', '{}'::jsonb)
			`, testWorkspaceID, workItemID, testUserID, fixture.label("duplicate-"+status), status)
			requirePgConstraint(t, err, "23505", "idx_agent_run_github_work_item_active")
		})
	}

	if _, err := testPool.Exec(ctx, `UPDATE agent_run SET status = 'failed' WHERE id = $1`, firstRunID); err != nil {
		t.Fatalf("finish first run: %v", err)
	}

	if _, err := testPool.Exec(ctx, `
		INSERT INTO agent_run (
			workspace_id, github_work_item_id, principal_user_id,
			title, status, source, work_packet
		) VALUES ($1, $2, $3, $4, 'queued', 'github_issue', '{}'::jsonb)
	`, testWorkspaceID, workItemID, testUserID, fixture.label("second-attempt")); err != nil {
		t.Fatalf("terminal run should allow requeue: %v", err)
	}
}

type githubIssueIntakeFixture struct {
	installationID int64
	prefix         string
}

func newGitHubIssueIntakeFixture(t *testing.T) githubIssueIntakeFixture {
	t.Helper()
	return githubIssueIntakeFixture{
		installationID: time.Now().UnixNano(),
		prefix:         "issue-intake-" + uuid.NewString(),
	}
}

func (f githubIssueIntakeFixture) label(suffix string) string {
	return f.prefix + "-" + suffix
}

func createGitHubIssueIntakeWorkspace(t *testing.T, ctx context.Context, label string) string {
	t.Helper()
	var workspaceID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO workspace (name, slug, description, issue_prefix)
		VALUES ($1, $2, 'GitHub issue intake tenant test', 'GIT')
		RETURNING id
	`, label, label).Scan(&workspaceID); err != nil {
		t.Fatalf("create foreign workspace: %v", err)
	}
	return workspaceID
}

func createGitHubIssueIntakeInstallation(t *testing.T, ctx context.Context, workspaceID string, installationID int64, label string) {
	t.Helper()
	if _, err := testPool.Exec(ctx, `
		INSERT INTO github_installation (
			workspace_id, installation_id, account_login, account_type, connected_by_id
		) VALUES ($1, $2, $3, 'User', $4)
	`, workspaceID, installationID, label, testUserID); err != nil {
		t.Fatalf("create installation: %v", err)
	}
}

func createGitHubIssueIntakeWorkItem(t *testing.T, ctx context.Context, workspaceID string, installationID int64, label string) string {
	t.Helper()
	var workItemID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO github_work_item (
			workspace_id, installation_id, repository_id, repo_owner, repo_name,
			issue_node_id, issue_number, title, body, state, html_url,
			author_login, labels, assignees, source_updated_at, last_delivery_id
		) VALUES (
			$1, $2, $3, 'acme', 'widget', $4, 1, $5, '', 'open',
			'https://github.com/acme/widget/issues/1', 'octocat', '[]'::jsonb,
			'[]'::jsonb, now(), $6
		)
		RETURNING id
	`, workspaceID, installationID, installationID, label, label, label).Scan(&workItemID); err != nil {
		t.Fatalf("create work item: %v", err)
	}
	return workItemID
}

func createGitHubIssueIntakeRun(t *testing.T, ctx context.Context, workspaceID, workItemID, title, status string) string {
	t.Helper()
	var runID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_run (
			workspace_id, github_work_item_id, principal_user_id,
			title, status, source, work_packet
		) VALUES ($1, $2, $3, $4, $5, 'github_issue', '{}'::jsonb)
		RETURNING id
	`, workspaceID, workItemID, testUserID, title, status).Scan(&runID); err != nil {
		t.Fatalf("create agent run: %v", err)
	}
	return runID
}

func createGitHubIssueIntakeDelivery(t *testing.T, ctx context.Context, workspaceID string, installationID int64, deliveryID string) string {
	t.Helper()
	var id string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO github_webhook_delivery (
			workspace_id, installation_id, delivery_id, event_type, action, sender_login
		) VALUES ($1, $2, $3, 'issues', 'opened', 'octocat')
		RETURNING id
	`, workspaceID, installationID, deliveryID).Scan(&id); err != nil {
		t.Fatalf("create delivery: %v", err)
	}
	return id
}

func cleanupGitHubIssueIntakeInstallation(t *testing.T, installationIDs ...int64) {
	t.Helper()
	ctx := context.Background()
	for _, installationID := range installationIDs {
		cleanupGitHubIssueIntakeExec(t, ctx, `DELETE FROM github_webhook_delivery WHERE installation_id = $1`, installationID)
		cleanupGitHubIssueIntakeExec(t, ctx, `
			DELETE FROM agent_run
			WHERE github_work_item_id IN (
				SELECT id FROM github_work_item WHERE installation_id = $1
			)
		`, installationID)
		cleanupGitHubIssueIntakeExec(t, ctx, `DELETE FROM github_work_item WHERE installation_id = $1`, installationID)
		cleanupGitHubIssueIntakeExec(t, ctx, `DELETE FROM github_installation WHERE installation_id = $1`, installationID)
	}
}

func cleanupGitHubIssueIntakeWorkspace(t *testing.T, workspaceID string) {
	t.Helper()
	cleanupGitHubIssueIntakeExec(t, context.Background(), `DELETE FROM workspace WHERE id = $1`, workspaceID)
}

func cleanupGitHubIssueIntakeExec(t *testing.T, ctx context.Context, query string, args ...any) {
	t.Helper()
	if _, err := testPool.Exec(ctx, query, args...); err != nil {
		t.Errorf("cleanup %q: %v", query, err)
	}
}

func requirePgConstraint(t *testing.T, err error, code, constraint string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected PostgreSQL %s violation for %s", code, constraint)
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected PostgreSQL %s violation for %s, got %T: %v", code, constraint, err, err)
	}
	if pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Fatalf("expected PostgreSQL %s violation for %s, got code=%s constraint=%s: %v", code, constraint, pgErr.Code, pgErr.ConstraintName, err)
	}
}
