package handler

import (
	"context"
	"testing"
)

func TestGitHubIssueIntakeSchemaAllowsOnlyOneActiveRun(t *testing.T) {
	ctx := context.Background()
	const installationID int64 = 91130001

	_, err := testPool.Exec(ctx, `
		INSERT INTO github_installation (
			workspace_id, installation_id, account_login, account_type, connected_by_id
		) VALUES ($1, $2, 'issue-intake-schema', 'User', $3)
	`, testWorkspaceID, installationID, testUserID)
	if err != nil {
		t.Fatalf("create installation: %v", err)
	}
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `
			DELETE FROM agent_run
			WHERE github_work_item_id IN (
				SELECT id FROM github_work_item WHERE installation_id = $1
			)
		`, installationID)
		testPool.Exec(context.Background(), `DELETE FROM github_webhook_delivery WHERE installation_id = $1`, installationID)
		testPool.Exec(context.Background(), `DELETE FROM github_work_item WHERE installation_id = $1`, installationID)
		testPool.Exec(context.Background(), `DELETE FROM github_installation WHERE installation_id = $1`, installationID)
	})

	var workItemID string
	err = testPool.QueryRow(ctx, `
		INSERT INTO github_work_item (
			workspace_id, installation_id, repository_id, repo_owner, repo_name,
			issue_node_id, issue_number, title, body, state, html_url,
			author_login, labels, assignees, source_updated_at, last_delivery_id
		) VALUES (
			$1, $2, 101, 'acme', 'widget',
			'I_schema_113', 113, 'Schema test', '', 'open',
			'https://github.com/acme/widget/issues/113',
			'octocat', '["multica:ready"]'::jsonb, '[]'::jsonb,
			'2026-07-13T05:00:00Z', 'delivery-schema-113'
		)
		RETURNING id
	`, testWorkspaceID, installationID).Scan(&workItemID)
	if err != nil {
		t.Fatalf("create work item: %v", err)
	}

	var firstRunID string
	err = testPool.QueryRow(ctx, `
		INSERT INTO agent_run (
			workspace_id, github_work_item_id, principal_user_id,
			title, status, source, work_packet
		) VALUES ($1, $2, $3, 'Schema test', 'queued', 'github_issue', '{}'::jsonb)
		RETURNING id
	`, testWorkspaceID, workItemID, testUserID).Scan(&firstRunID)
	if err != nil {
		t.Fatalf("create first run: %v", err)
	}

	_, err = testPool.Exec(ctx, `
		INSERT INTO agent_run (
			workspace_id, github_work_item_id, principal_user_id,
			title, status, source, work_packet
		) VALUES ($1, $2, $3, 'Duplicate', 'queued', 'github_issue', '{}'::jsonb)
	`, testWorkspaceID, workItemID, testUserID)
	if err == nil {
		t.Fatal("expected active-run uniqueness violation")
	}

	_, err = testPool.Exec(ctx, `UPDATE agent_run SET status = 'failed' WHERE id = $1`, firstRunID)
	if err != nil {
		t.Fatalf("finish first run: %v", err)
	}

	_, err = testPool.Exec(ctx, `
		INSERT INTO agent_run (
			workspace_id, github_work_item_id, principal_user_id,
			title, status, source, work_packet
		) VALUES ($1, $2, $3, 'Second attempt', 'queued', 'github_issue', '{}'::jsonb)
	`, testWorkspaceID, workItemID, testUserID)
	if err != nil {
		t.Fatalf("terminal run should allow requeue: %v", err)
	}
}
