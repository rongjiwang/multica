-- name: CreateGitHubWebhookDelivery :one
INSERT INTO github_webhook_delivery (
    workspace_id, installation_id, delivery_id, event_type, action,
    sender_id, sender_login
) VALUES ($1, $2, $3, $4, $5, sqlc.narg('sender_id'), $6)
ON CONFLICT (installation_id, delivery_id) DO NOTHING
RETURNING *;

-- name: UpsertGitHubWorkItem :one
INSERT INTO github_work_item (
    workspace_id, installation_id, repository_id, repo_owner, repo_name,
    issue_node_id, issue_number, title, body, state, html_url,
    author_login, labels, assignees, source_updated_at, last_delivery_id
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9, $10, $11,
    $12, $13, $14, $15, $16
)
ON CONFLICT (installation_id, repository_id, issue_number) DO UPDATE SET
    issue_node_id = EXCLUDED.issue_node_id,
    repo_owner = EXCLUDED.repo_owner,
    repo_name = EXCLUDED.repo_name,
    title = EXCLUDED.title,
    body = EXCLUDED.body,
    state = EXCLUDED.state,
    html_url = EXCLUDED.html_url,
    author_login = EXCLUDED.author_login,
    labels = EXCLUDED.labels,
    assignees = EXCLUDED.assignees,
    source_updated_at = EXCLUDED.source_updated_at,
    last_delivery_id = EXCLUDED.last_delivery_id,
    updated_at = now()
WHERE EXCLUDED.source_updated_at >= github_work_item.source_updated_at
RETURNING *;

-- name: GetGitHubWorkItem :one
SELECT * FROM github_work_item
WHERE installation_id = $1 AND repository_id = $2 AND issue_number = $3;

-- name: CreateQueuedGitHubRun :one
INSERT INTO agent_run (
    workspace_id, github_work_item_id, principal_user_id,
    title, status, source, work_packet
) VALUES ($1, $2, sqlc.narg('principal_user_id'), $3, 'queued', 'github_issue', $4)
ON CONFLICT (github_work_item_id)
    WHERE github_work_item_id IS NOT NULL
      AND status IN (
          'queued', 'preparing', 'running', 'validating', 'reviewing', 'publishing'
      )
DO NOTHING
RETURNING *;

-- name: GetActiveGitHubRun :one
SELECT * FROM agent_run
WHERE github_work_item_id = $1
  AND status IN (
      'queued', 'preparing', 'running', 'validating', 'reviewing', 'publishing'
  )
ORDER BY created_at ASC
LIMIT 1;

-- name: CreateGitHubQueuedRunEvent :exec
INSERT INTO agent_run_event (
    run_id, seq, event_type, state, status, summary, detail, metadata
) VALUES (
    $1, 1, 'github.issue.queued', 'queued', 'accepted',
    'GitHub Issue admitted to the Multica queue', '', $2
)
ON CONFLICT (run_id, event_type) DO NOTHING;

-- name: MarkGitHubWebhookDeliveryProcessed :one
UPDATE github_webhook_delivery
SET status = 'processed',
    outcome = $2,
    work_item_id = $3,
    run_id = sqlc.narg('run_id'),
    processed_at = now()
WHERE id = $1
RETURNING *;

-- name: GetGitHubWebhookDelivery :one
SELECT * FROM github_webhook_delivery
WHERE installation_id = $1 AND delivery_id = $2;
