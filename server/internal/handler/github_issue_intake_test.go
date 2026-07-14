package handler

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

func TestRequestedGitHubAgent(t *testing.T) {
	tests := []struct {
		name    string
		labels  []ghIssueLabel
		want    string
		wantErr bool
	}{
		{name: "default", labels: []ghIssueLabel{{Name: githubReadyLabel}}},
		{
			name: "named",
			labels: []ghIssueLabel{
				{Name: githubReadyLabel},
				{Name: githubAgentLabelPrefix + "builder"},
			},
			want: "builder",
		},
		{
			name: "same label deduplicated",
			labels: []ghIssueLabel{
				{Name: githubAgentLabelPrefix + "builder"},
				{Name: githubAgentLabelPrefix + "builder"},
			},
			want: "builder",
		},
		{
			name: "ambiguous",
			labels: []ghIssueLabel{
				{Name: githubAgentLabelPrefix + "builder"},
				{Name: githubAgentLabelPrefix + "reviewer"},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := requestedGitHubAgent(tt.labels)
			if (err != nil) != tt.wantErr {
				t.Fatalf("requestedGitHubAgent() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("requestedGitHubAgent() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHandleGitHubIssueEventQueuesOneRun(t *testing.T) {
	fixture := newGitHubIssueAdmissionFixture(t)
	body := fixture.payload(
		t,
		"labeled",
		githubReadyLabel,
		"Ready for Multica",
		githubAgentLabelPrefix+"builder",
	)

	if err := testHandler.handleGitHubIssueEvent(
		context.Background(), "delivery-ready-1", body,
	); err != nil {
		t.Fatalf("handleGitHubIssueEvent: %v", err)
	}

	var source, status, principalUserID string
	var repository, deliveryID, senderLogin, requestedAgent, snapshotTitle string
	var packetPrincipalUserID, packetSenderID, packetSenderLogin, packetSenderType, packetRequestedAgent string
	var eventPrincipalUserID, eventSenderID, eventSenderLogin, eventRequestedAgent, eventDeliveryID string
	var runCount, eventCount int
	err := testPool.QueryRow(context.Background(), `
		SELECT r.source, r.status, r.principal_user_id::text,
		       r.work_packet->'github'->>'repository',
		       r.work_packet->'github'->>'delivery_id',
		       r.work_packet->'authorization'->>'sender_login',
		       r.work_packet->'delegation'->>'requested_agent',
		       r.work_packet->'issue_snapshot'->>'title',
		       COUNT(*) OVER (),
		       (SELECT COUNT(*) FROM agent_run_event e WHERE e.run_id = r.id),
		       r.work_packet->'authorization'->>'principal_user_id',
		       r.work_packet->'authorization'->>'sender_id',
		       r.work_packet->'authorization'->>'sender_login',
		       r.work_packet->'authorization'->>'sender_type',
		       r.work_packet->'delegation'->>'requested_agent',
		       (SELECT e.metadata->>'principal_user_id' FROM agent_run_event e WHERE e.run_id = r.id),
		       (SELECT e.metadata->>'github_sender_id' FROM agent_run_event e WHERE e.run_id = r.id),
		       (SELECT e.metadata->>'github_sender_login' FROM agent_run_event e WHERE e.run_id = r.id),
		       (SELECT e.metadata->>'requested_agent' FROM agent_run_event e WHERE e.run_id = r.id),
		       (SELECT e.metadata->>'delivery_id' FROM agent_run_event e WHERE e.run_id = r.id)
		FROM agent_run r
		JOIN github_work_item wi ON wi.id = r.github_work_item_id
		WHERE wi.installation_id = $1 AND wi.issue_number = 42
	`, fixture.installationID).Scan(
		&source,
		&status,
		&principalUserID,
		&repository,
		&deliveryID,
		&senderLogin,
		&requestedAgent,
		&snapshotTitle,
		&runCount,
		&eventCount,
		&packetPrincipalUserID,
		&packetSenderID,
		&packetSenderLogin,
		&packetSenderType,
		&packetRequestedAgent,
		&eventPrincipalUserID,
		&eventSenderID,
		&eventSenderLogin,
		&eventRequestedAgent,
		&eventDeliveryID,
	)
	if err != nil {
		t.Fatalf("load queued run: %v", err)
	}
	if source != "github_issue" || status != "queued" {
		t.Fatalf("run = source %q status %q", source, status)
	}
	if principalUserID != testUserID {
		t.Fatalf("principal_user_id = %q, want %q", principalUserID, testUserID)
	}
	if repository != "acme/widget" ||
		deliveryID != "delivery-ready-1" ||
		senderLogin != "operator" ||
		requestedAgent != "builder" ||
		snapshotTitle != "Ready for Multica" {
		t.Fatalf(
			"snapshot repository=%q delivery=%q sender=%q agent=%q title=%q",
			repository,
			deliveryID,
			senderLogin,
			requestedAgent,
			snapshotTitle,
		)
	}
	if runCount != 1 || eventCount != 1 {
		t.Fatalf("run_count = %d event_count = %d", runCount, eventCount)
	}
	if packetPrincipalUserID != testUserID ||
		packetSenderID != "7001" ||
		packetSenderLogin != "operator" ||
		packetSenderType != "User" ||
		packetRequestedAgent != "builder" {
		t.Fatalf(
			"work packet authorization principal=%q sender=%q/%q/%q requested_agent=%q",
			packetPrincipalUserID,
			packetSenderID,
			packetSenderLogin,
			packetSenderType,
			packetRequestedAgent,
		)
	}
	if eventPrincipalUserID != testUserID ||
		eventSenderID != "7001" ||
		eventSenderLogin != "operator" ||
		eventRequestedAgent != "builder" ||
		eventDeliveryID != "delivery-ready-1" {
		t.Fatalf(
			"queue event principal=%q sender=%q/%q requested_agent=%q delivery=%q",
			eventPrincipalUserID,
			eventSenderID,
			eventSenderLogin,
			eventRequestedAgent,
			eventDeliveryID,
		)
	}
}

func TestHandleGitHubIssueEventReusesActiveRunAcrossDeliveries(t *testing.T) {
	fixture := newGitHubIssueAdmissionFixture(t)

	first := fixture.payload(t, "labeled", githubReadyLabel, "First title")
	if err := testHandler.handleGitHubIssueEvent(
		context.Background(), "delivery-active-1", first,
	); err != nil {
		t.Fatalf("first delivery: %v", err)
	}

	second := fixture.payloadAt(
		t,
		"labeled",
		githubReadyLabel,
		"Updated title",
		"2026-07-13T05:30:01Z",
	)
	if err := testHandler.handleGitHubIssueEvent(
		context.Background(), "delivery-active-2", second,
	); err != nil {
		t.Fatalf("second delivery: %v", err)
	}

	var title string
	err := testPool.QueryRow(context.Background(), `
		SELECT wi.title
		FROM github_work_item wi
		WHERE wi.installation_id = $1 AND wi.issue_number = 42
	`, fixture.installationID).Scan(&title)
	if err != nil {
		t.Fatalf("load projection: %v", err)
	}
	if title != "Updated title" {
		t.Fatalf("title = %q", title)
	}

	deliveries := make(map[string]struct {
		outcome string
		runID   string
	})
	rows, err := testPool.Query(context.Background(), `
		SELECT delivery_id, outcome, COALESCE(run_id::text, '')
		FROM github_webhook_delivery
		WHERE installation_id = $1
		ORDER BY delivery_id
	`, fixture.installationID)
	if err != nil {
		t.Fatalf("load deliveries: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var deliveryID, outcome, runID string
		if err := rows.Scan(&deliveryID, &outcome, &runID); err != nil {
			t.Fatalf("scan delivery: %v", err)
		}
		deliveries[deliveryID] = struct {
			outcome string
			runID   string
		}{outcome: outcome, runID: runID}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate deliveries: %v", err)
	}
	firstDelivery, firstOK := deliveries["delivery-active-1"]
	secondDelivery, secondOK := deliveries["delivery-active-2"]
	if !firstOK || !secondOK ||
		firstDelivery.outcome != "queued" ||
		secondDelivery.outcome != "active_run" ||
		firstDelivery.runID == "" ||
		secondDelivery.runID == "" ||
		firstDelivery.runID != secondDelivery.runID {
		t.Fatalf("deliveries = %#v", deliveries)
	}

	_, _, runCount, eventCount := githubIssueIntakeCounts(t, fixture.installationID)
	if runCount != 1 || eventCount != 1 {
		t.Fatalf("run_count = %d event_count = %d", runCount, eventCount)
	}
}

func TestHandleGitHubIssueEventConcurrentReadyDeliveriesReuseOneRun(t *testing.T) {
	fixture := newGitHubIssueAdmissionFixture(t)
	createGitHubIssueIntakePayloadWorkItem(t, fixture)

	ctx := context.Background()
	lockTx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin work item lock transaction: %v", err)
	}
	lockReleased := false
	releaseLock := func() error {
		if lockReleased {
			return nil
		}
		if err := lockTx.Rollback(ctx); err != nil {
			return err
		}
		lockReleased = true
		return nil
	}

	var lockedWorkItemID string
	if err := lockTx.QueryRow(ctx, `
		SELECT id::text
		FROM github_work_item
		WHERE installation_id = $1 AND repository_id = 202 AND issue_number = 42
		FOR UPDATE
	`, fixture.installationID).Scan(&lockedWorkItemID); err != nil {
		_ = releaseLock()
		t.Fatalf("lock target work item: %v", err)
	}
	if lockedWorkItemID == "" {
		_ = releaseLock()
		t.Fatal("locked work item ID is empty")
	}

	deliveries := []struct {
		id   string
		body []byte
	}{
		{id: "delivery-concurrent-1", body: fixture.payload(t, "labeled", githubReadyLabel, "Ready concurrently")},
		{id: "delivery-concurrent-2", body: fixture.payload(t, "labeled", githubReadyLabel, "Ready concurrently")},
	}

	start := make(chan struct{})
	workerReady := make(chan struct{}, len(deliveries))
	errs := make(chan error, len(deliveries))
	handlerCtx, cancelHandlers := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancelHandlers()
		_ = releaseLock()
		wg.Wait()
	}()
	for _, delivery := range deliveries {
		delivery := delivery
		wg.Add(1)
		go func() {
			defer wg.Done()
			workerReady <- struct{}{}
			<-start
			errs <- testHandler.handleGitHubIssueEvent(handlerCtx, delivery.id, delivery.body)
		}()
	}
	for range deliveries {
		<-workerReady
	}
	close(start)

	waiters, waitErr := waitForGitHubWorkItemUpsertWaiters(ctx, 5*time.Second)
	releaseErr := releaseLock()
	if releaseErr != nil {
		cancelHandlers()
	}
	wg.Wait()
	close(errs)
	if waitErr != nil {
		t.Fatal(waitErr)
	}
	if releaseErr != nil {
		t.Fatalf("release work item lock: %v", releaseErr)
	}
	t.Logf("observed %d concurrent UpsertGitHubWorkItem lock waiters", waiters)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent delivery: %v", err)
		}
	}

	var deliveryCount, queuedCount, activeRunCount, nonNullRunCount, distinctRunCount int
	err = testPool.QueryRow(context.Background(), `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE outcome = 'queued'),
		       COUNT(*) FILTER (WHERE outcome = 'active_run'),
		       COUNT(run_id),
		       COUNT(DISTINCT run_id)
		FROM github_webhook_delivery
		WHERE installation_id = $1
	`, fixture.installationID).Scan(
		&deliveryCount,
		&queuedCount,
		&activeRunCount,
		&nonNullRunCount,
		&distinctRunCount,
	)
	if err != nil {
		t.Fatalf("load concurrent deliveries: %v", err)
	}
	if deliveryCount != 2 || queuedCount != 1 || activeRunCount != 1 ||
		nonNullRunCount != 2 || distinctRunCount != 1 {
		t.Fatalf(
			"delivery_count=%d queued=%d active_run=%d non_null_runs=%d distinct_runs=%d",
			deliveryCount,
			queuedCount,
			activeRunCount,
			nonNullRunCount,
			distinctRunCount,
		)
	}

	countedDeliveries, workItemCount, runCount, eventCount := githubIssueIntakeCounts(t, fixture.installationID)
	if countedDeliveries != 2 || workItemCount != 1 || runCount != 1 || eventCount != 1 {
		t.Fatalf(
			"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			countedDeliveries,
			workItemCount,
			runCount,
			eventCount,
		)
	}
}

func TestHandleGitHubIssueEventRejectsInvalidActionShape(t *testing.T) {
	tests := []struct {
		name         string
		action       string
		appliedLabel string
	}{
		{name: "blank action", action: " ", appliedLabel: githubReadyLabel},
		{name: "labeled without applied label", action: "labeled", appliedLabel: ""},
		{name: "labeled with whitespace applied label", action: "labeled", appliedLabel: " \t"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newGitHubIssueAdmissionFixture(t)
			body := fixture.payload(t, tt.action, tt.appliedLabel, "Invalid action shape")

			err := testHandler.handleGitHubIssueEvent(context.Background(), fixture.label("invalid-action"), body)
			if !errors.Is(err, errInvalidGitHubIssuePayload) {
				t.Fatalf("error = %v, want errInvalidGitHubIssuePayload", err)
			}

			deliveryCount, workItemCount, runCount, eventCount := githubIssueIntakeCounts(t, fixture.installationID)
			if deliveryCount != 0 || workItemCount != 0 || runCount != 0 || eventCount != 0 {
				t.Fatalf(
					"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
					deliveryCount,
					workItemCount,
					runCount,
					eventCount,
				)
			}
		})
	}
}

func TestHandleGitHubIssueEventRollsBackAfterDeliveryClaim(t *testing.T) {
	fixture := newGitHubIssueAdmissionFixture(t)
	body := fixture.payload(t, "labeled", githubReadyLabel, "Invalid\x00title")

	err := testHandler.handleGitHubIssueEvent(context.Background(), "delivery-rollback", body)
	if err == nil {
		t.Fatal("handleGitHubIssueEvent() error = nil, want PostgreSQL write error")
	}
	if !strings.Contains(err.Error(), "upsert github work item") {
		t.Fatalf("error = %v, want upsert github work item wrapper", err)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %T %v, want PostgreSQL error", err, err)
	}
	t.Logf("observed NUL-text SQLSTATE %s", pgErr.Code)
	if pgErr.Code != "22021" {
		t.Fatalf("NUL-text SQLSTATE = %s, want 22021", pgErr.Code)
	}

	deliveryCount, workItemCount, runCount, eventCount := githubIssueIntakeCounts(t, fixture.installationID)
	if deliveryCount != 0 || workItemCount != 0 || runCount != 0 || eventCount != 0 {
		t.Fatalf(
			"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			deliveryCount,
			workItemCount,
			runCount,
			eventCount,
		)
	}

	validBody := fixture.payload(t, "labeled", githubReadyLabel, "Recovered delivery")
	if err := testHandler.handleGitHubIssueEvent(context.Background(), "delivery-rollback", validBody); err != nil {
		t.Fatalf("retry rolled-back delivery: %v", err)
	}
	deliveryCount, workItemCount, runCount, eventCount = githubIssueIntakeCounts(t, fixture.installationID)
	if deliveryCount != 1 || workItemCount != 1 || runCount != 1 || eventCount != 1 {
		t.Fatalf(
			"retry delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			deliveryCount,
			workItemCount,
			runCount,
			eventCount,
		)
	}
}

func TestHandleGitHubIssueEventRequiresPrincipal(t *testing.T) {
	fixture := newGitHubIssueAdmissionFixture(t)
	if _, err := testPool.Exec(
		context.Background(),
		`UPDATE github_installation SET connected_by_id = NULL WHERE installation_id = $1`,
		fixture.installationID,
	); err != nil {
		t.Fatalf("clear principal: %v", err)
	}
	body := fixture.payload(t, "labeled", githubReadyLabel, "No principal")

	err := testHandler.handleGitHubIssueEvent(
		context.Background(),
		"delivery-no-principal",
		body,
	)
	if err == nil || !strings.Contains(err.Error(), "no authorizing principal") {
		t.Fatalf("error = %v", err)
	}

	var count int
	if queryErr := testPool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM github_work_item WHERE installation_id = $1
	`, fixture.installationID).Scan(&count); queryErr != nil {
		t.Fatalf("count work items: %v", queryErr)
	}
	if count != 0 {
		t.Fatalf("work item count = %d, want 0", count)
	}
}

func TestGitHubIssueReadyWebhookQueuesExactlyOnce(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)
	body := fixture.payload(t, "labeled", githubReadyLabel, "HTTP ready")
	deliveryID := fixture.label("delivery-http")

	for i := 0; i < 2; i++ {
		rec := postGitHubIssueWebhook(
			t,
			body,
			deliveryID,
			signGitHubPayload("issue-intake-secret", body),
		)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("attempt %d: status = %d body = %s", i+1, rec.Code, rec.Body.String())
		}
	}

	var deliveries, runs int
	err := testPool.QueryRow(context.Background(), `
		SELECT
			(SELECT COUNT(*) FROM github_webhook_delivery
			 WHERE installation_id = $1 AND delivery_id = $2),
			(SELECT COUNT(*) FROM agent_run r
			 JOIN github_work_item wi ON wi.id = r.github_work_item_id
			 WHERE wi.installation_id = $1 AND wi.issue_number = 42)
	`, fixture.installationID, deliveryID).Scan(&deliveries, &runs)
	if err != nil {
		t.Fatalf("count intake rows: %v", err)
	}
	if deliveries != 1 || runs != 1 {
		t.Fatalf("deliveries = %d runs = %d", deliveries, runs)
	}
}

func TestGitHubIssueWebhookRequiresDeliveryID(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)
	body := fixture.payload(t, "labeled", githubReadyLabel, "Missing delivery")

	for _, deliveryID := range []string{"", " \t"} {
		t.Run(fmt.Sprintf("%q", deliveryID), func(t *testing.T) {
			rec := postGitHubIssueWebhook(
				t,
				body,
				deliveryID,
				signGitHubPayload("issue-intake-secret", body),
			)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
			}
		})
	}

	deliveries, workItems, runs, events := githubIssueIntakeCounts(t, fixture.installationID)
	if deliveries != 0 || workItems != 0 || runs != 0 || events != 0 {
		t.Fatalf(
			"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			deliveries,
			workItems,
			runs,
			events,
		)
	}
}

func TestGitHubIssueWebhookRejectsMalformedPayload(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)
	body := []byte(`{}`)
	deliveryID := fixture.label("delivery-malformed")
	rec := postGitHubIssueWebhook(
		t,
		body,
		deliveryID,
		signGitHubPayload("issue-intake-secret", body),
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	deliveries, workItems, runs, events := githubIssueIntakeCounts(t, fixture.installationID)
	if deliveries != 0 || workItems != 0 || runs != 0 || events != 0 {
		t.Fatalf(
			"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			deliveries,
			workItems,
			runs,
			events,
		)
	}
}

func TestGitHubIssueWebhookRejectsInvalidSignature(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)
	body := fixture.payload(t, "labeled", githubReadyLabel, "Bad signature")

	rec := postGitHubIssueWebhook(t, body, fixture.label("delivery-invalid-signature"), "sha256=00")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	deliveries, workItems, runs, events := githubIssueIntakeCounts(t, fixture.installationID)
	if deliveries != 0 || workItems != 0 || runs != 0 || events != 0 {
		t.Fatalf(
			"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			deliveries,
			workItems,
			runs,
			events,
		)
	}
}

func TestGitHubIssueWebhookIgnoresUnknownInstallation(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueIntakeFixture(t)
	body := fixture.payload(t, "labeled", githubReadyLabel, "Unknown install")

	rec := postGitHubIssueWebhook(
		t,
		body,
		fixture.label("delivery-unknown-installation"),
		signGitHubPayload("issue-intake-secret", body),
	)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	deliveries, workItems, runs, events := githubIssueIntakeCounts(t, fixture.installationID)
	if deliveries != 0 || workItems != 0 || runs != 0 || events != 0 {
		t.Fatalf(
			"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			deliveries,
			workItems,
			runs,
			events,
		)
	}
}

func TestGitHubIssueWebhookProjectsNonReadyEvents(t *testing.T) {
	tests := []struct {
		name         string
		action       string
		appliedLabel string
	}{
		{name: "edited", action: "edited"},
		{name: "unrelated label", action: "labeled", appliedLabel: "bug"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
			fixture := newGitHubIssueAdmissionFixture(t)
			body := fixture.payload(t, tt.action, tt.appliedLabel, "Projection only")

			rec := postGitHubIssueWebhook(
				t,
				body,
				fixture.label("delivery-projection"),
				signGitHubPayload("issue-intake-secret", body),
			)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
			}

			deliveries, workItems, runs, events := githubIssueIntakeCounts(t, fixture.installationID)
			if deliveries != 1 || workItems != 1 || runs != 0 || events != 0 {
				t.Fatalf(
					"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
					deliveries,
					workItems,
					runs,
					events,
				)
			}
		})
	}
}

func TestGitHubIssueWebhookFailsClosedOnAmbiguousAgent(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)
	body := fixture.payload(
		t,
		"labeled",
		githubReadyLabel,
		"Ambiguous agent",
		githubAgentLabelPrefix+"builder",
		githubAgentLabelPrefix+"reviewer",
	)
	deliveryID := fixture.label("delivery-ambiguous-agent")

	rec := postGitHubIssueWebhook(
		t,
		body,
		deliveryID,
		signGitHubPayload("issue-intake-secret", body),
	)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	var outcome string
	var runs int
	err := testPool.QueryRow(context.Background(), `
		SELECT d.outcome,
		       (SELECT COUNT(*) FROM agent_run r
		        JOIN github_work_item wi ON wi.id = r.github_work_item_id
		        WHERE wi.installation_id = $1)
		FROM github_webhook_delivery d
		WHERE d.installation_id = $1 AND d.delivery_id = $2
	`, fixture.installationID, deliveryID).Scan(&outcome, &runs)
	if err != nil {
		t.Fatalf("load ambiguous outcome: %v", err)
	}
	if outcome != "ambiguous_agent" || runs != 0 {
		t.Fatalf("outcome = %q runs = %d", outcome, runs)
	}
}

func TestGitHubIssueWebhookReusesRunForDistinctReadyDelivery(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)

	for i := 1; i <= 2; i++ {
		body := fixture.payload(t, "labeled", githubReadyLabel, fmt.Sprintf("Ready delivery %d", i))
		rec := postGitHubIssueWebhook(
			t,
			body,
			fixture.label(fmt.Sprintf("delivery-ready-%d", i)),
			signGitHubPayload("issue-intake-secret", body),
		)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("delivery %d: status = %d body = %s", i, rec.Code, rec.Body.String())
		}
	}

	var outcome string
	var runs int
	err := testPool.QueryRow(context.Background(), `
		SELECT d.outcome,
		       (SELECT COUNT(*) FROM agent_run r
		        JOIN github_work_item wi ON wi.id = r.github_work_item_id
		        WHERE wi.installation_id = $1)
		FROM github_webhook_delivery d
		WHERE d.installation_id = $1 AND d.delivery_id = $2
	`, fixture.installationID, fixture.label("delivery-ready-2")).Scan(&outcome, &runs)
	if err != nil {
		t.Fatalf("load second delivery: %v", err)
	}
	if outcome != "active_run" || runs != 1 {
		t.Fatalf("outcome = %q runs = %d", outcome, runs)
	}
}

func TestGitHubIssueWebhookDoesNotApplyStaleProjection(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)

	newer := fixture.payloadAt(t, "edited", "", "Newer title", "2026-07-13T06:00:00Z")
	newerRec := postGitHubIssueWebhook(
		t,
		newer,
		fixture.label("delivery-newer"),
		signGitHubPayload("issue-intake-secret", newer),
	)
	if newerRec.Code != http.StatusAccepted {
		t.Fatalf("newer status = %d body = %s", newerRec.Code, newerRec.Body.String())
	}

	older := fixture.payloadAt(t, "labeled", githubReadyLabel, "Older title", "2026-07-13T05:00:00Z")
	olderDeliveryID := fixture.label("delivery-older")
	olderRec := postGitHubIssueWebhook(
		t,
		older,
		olderDeliveryID,
		signGitHubPayload("issue-intake-secret", older),
	)
	if olderRec.Code != http.StatusAccepted {
		t.Fatalf("older status = %d body = %s", olderRec.Code, olderRec.Body.String())
	}

	var title, outcome string
	var runs int
	err := testPool.QueryRow(context.Background(), `
		SELECT wi.title, d.outcome,
		       (SELECT COUNT(*) FROM agent_run r WHERE r.github_work_item_id = wi.id)
		FROM github_work_item wi
		JOIN github_webhook_delivery d ON d.work_item_id = wi.id
		WHERE wi.installation_id = $1 AND d.delivery_id = $2
	`, fixture.installationID, olderDeliveryID).Scan(&title, &outcome, &runs)
	if err != nil {
		t.Fatalf("load stale outcome: %v", err)
	}
	if title != "Newer title" || outcome != "stale" || runs != 0 {
		t.Fatalf("title = %q outcome = %q runs = %d", title, outcome, runs)
	}
}

func TestGitHubIssueWebhookReturnsInternalErrorWithoutLeak(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	fixture := newGitHubIssueAdmissionFixture(t)
	body := fixture.payload(t, "labeled", githubReadyLabel, "Invalid\x00title")

	rec := postGitHubIssueWebhook(
		t,
		body,
		fixture.label("delivery-internal-error"),
		signGitHubPayload("issue-intake-secret", body),
	)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "upsert github work item") || strings.Contains(rec.Body.String(), "22021") {
		t.Fatalf("internal error leaked: %s", rec.Body.String())
	}

	deliveries, workItems, runs, events := githubIssueIntakeCounts(t, fixture.installationID)
	if deliveries != 0 || workItems != 0 || runs != 0 || events != 0 {
		t.Fatalf(
			"delivery_count=%d work_item_count=%d run_count=%d event_count=%d",
			deliveries,
			workItems,
			runs,
			events,
		)
	}
}

func TestGitHubIssueWebhookLeavesUnrelatedEventsAcknowledged(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", "issue-intake-secret")
	body := []byte(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/github", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "repository")
	req.Header.Set("X-Hub-Signature-256", signGitHubPayload("issue-intake-secret", body))
	rec := httptest.NewRecorder()
	testHandler.HandleGitHubWebhook(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func signGitHubPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func postGitHubIssueWebhook(
	t *testing.T,
	body []byte,
	deliveryID string,
	signature string,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/github", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "issues")
	if deliveryID != "" {
		req.Header.Set("X-GitHub-Delivery", deliveryID)
	}
	req.Header.Set("X-Hub-Signature-256", signature)
	rec := httptest.NewRecorder()
	testHandler.HandleGitHubWebhook(rec, req)
	return rec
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

func newGitHubIssueAdmissionFixture(t *testing.T) githubIssueIntakeFixture {
	t.Helper()
	ctx := context.Background()
	fixture := newGitHubIssueIntakeFixture(t)
	createGitHubIssueIntakeInstallation(t, ctx, testWorkspaceID, fixture.installationID, fixture.label("installation"))
	t.Cleanup(func() {
		cleanupGitHubIssueIntakeInstallation(t, fixture.installationID)
	})
	return fixture
}

func (f githubIssueIntakeFixture) payload(
	t *testing.T,
	action string,
	appliedLabel string,
	title string,
	extraLabels ...string,
) []byte {
	t.Helper()
	return f.payloadAt(
		t,
		action,
		appliedLabel,
		title,
		"2026-07-13T05:30:00Z",
		extraLabels...,
	)
}

func (f githubIssueIntakeFixture) payloadAt(
	t *testing.T,
	action string,
	appliedLabel string,
	title string,
	updatedAt string,
	extraLabels ...string,
) []byte {
	t.Helper()
	labels := make([]map[string]any, 0, len(extraLabels)+1)
	seen := make(map[string]struct{})
	if appliedLabel != "" {
		labels = append(labels, map[string]any{"name": appliedLabel})
		seen[appliedLabel] = struct{}{}
	}
	for _, label := range extraLabels {
		if _, ok := seen[label]; ok {
			continue
		}
		labels = append(labels, map[string]any{"name": label})
		seen[label] = struct{}{}
	}

	payload := map[string]any{
		"action": action,
		"label":  map[string]any{"name": appliedLabel},
		"issue": map[string]any{
			"id":         4200,
			"node_id":    "I_issue_intake_42",
			"number":     42,
			"title":      title,
			"body":       "Acceptance criteria are in this issue.",
			"state":      "open",
			"html_url":   "https://github.com/acme/widget/issues/42",
			"updated_at": updatedAt,
			"user": map[string]any{
				"id":    7001,
				"login": "operator",
				"type":  "User",
			},
			"labels":    labels,
			"assignees": []any{},
		},
		"repository": map[string]any{
			"id":             202,
			"name":           "widget",
			"default_branch": "main",
			"owner":          map[string]any{"login": "acme"},
		},
		"installation": map[string]any{"id": f.installationID},
		"sender": map[string]any{
			"id":    7001,
			"login": "operator",
			"type":  "User",
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal github issue payload: %v", err)
	}
	return body
}

func githubIssueIntakeCounts(t *testing.T, installationID int64) (int, int, int, int) {
	t.Helper()
	var deliveryCount, workItemCount, runCount, eventCount int
	err := testPool.QueryRow(context.Background(), `
		SELECT
			(SELECT COUNT(*) FROM github_webhook_delivery WHERE installation_id = $1),
			(SELECT COUNT(*) FROM github_work_item WHERE installation_id = $1),
			(SELECT COUNT(*)
			 FROM agent_run r
			 JOIN github_work_item wi ON wi.id = r.github_work_item_id
			 WHERE wi.installation_id = $1),
			(SELECT COUNT(*)
			 FROM agent_run_event e
			 JOIN agent_run r ON r.id = e.run_id
			 JOIN github_work_item wi ON wi.id = r.github_work_item_id
			 WHERE wi.installation_id = $1)
	`, installationID).Scan(&deliveryCount, &workItemCount, &runCount, &eventCount)
	if err != nil {
		t.Fatalf("count github issue intake state: %v", err)
	}
	return deliveryCount, workItemCount, runCount, eventCount
}

func createGitHubIssueIntakePayloadWorkItem(t *testing.T, fixture githubIssueIntakeFixture) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), `
		INSERT INTO github_work_item (
			workspace_id, installation_id, repository_id, repo_owner, repo_name,
			issue_node_id, issue_number, title, body, state, html_url,
			author_login, labels, assignees, source_updated_at, last_delivery_id
		) VALUES (
			$1, $2, 202, 'acme', 'widget', 'I_issue_intake_42', 42,
			'Projected issue', 'Acceptance criteria are in this issue.', 'open',
			'https://github.com/acme/widget/issues/42', 'operator',
			'[]'::jsonb, '[]'::jsonb, '2026-07-13T05:30:00Z', $3
		)
	`, testWorkspaceID, fixture.installationID, fixture.label("projected-delivery")); err != nil {
		t.Fatalf("create projected work item: %v", err)
	}
}

func waitForGitHubWorkItemUpsertWaiters(ctx context.Context, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	for {
		var waiters int
		err := testPool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM pg_stat_activity
			WHERE datname = current_database()
			  AND usename = current_user
			  AND wait_event_type = 'Lock'
			  AND query LIKE '%-- name: UpsertGitHubWorkItem :one%'
			  AND query LIKE '%INSERT INTO github_work_item%'
		`).Scan(&waiters)
		if err != nil {
			return 0, fmt.Errorf("count github work item upsert waiters: %w", err)
		}
		if waiters >= 2 {
			return waiters, nil
		}
		if time.Now().After(deadline) {
			return waiters, fmt.Errorf("timed out waiting for two github work item upsert waiters; observed %d", waiters)
		}
		time.Sleep(20 * time.Millisecond)
	}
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
