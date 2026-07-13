ALTER TABLE github_installation
    ADD CONSTRAINT github_installation_installation_workspace_key
    UNIQUE (installation_id, workspace_id);

CREATE TABLE github_work_item (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    installation_id BIGINT NOT NULL,
    repository_id BIGINT NOT NULL,
    repo_owner TEXT NOT NULL,
    repo_name TEXT NOT NULL,
    issue_node_id TEXT NOT NULL,
    issue_number INTEGER NOT NULL CHECK (issue_number > 0),
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL CHECK (state IN ('open', 'closed')),
    html_url TEXT NOT NULL,
    author_login TEXT NOT NULL,
    labels JSONB NOT NULL DEFAULT '[]'::jsonb
        CHECK (jsonb_typeof(labels) = 'array'),
    assignees JSONB NOT NULL DEFAULT '[]'::jsonb
        CHECK (jsonb_typeof(assignees) = 'array'),
    source_updated_at TIMESTAMPTZ NOT NULL,
    last_delivery_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT github_work_item_installation_workspace_fkey
        FOREIGN KEY (installation_id, workspace_id)
        REFERENCES github_installation(installation_id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT github_work_item_id_workspace_key UNIQUE (id, workspace_id),
    UNIQUE (installation_id, repository_id, issue_number),
    UNIQUE (installation_id, issue_node_id)
);

CREATE INDEX idx_github_work_item_workspace_updated
    ON github_work_item(workspace_id, source_updated_at DESC);

ALTER TABLE agent_run
    ADD COLUMN github_work_item_id UUID,
    ADD COLUMN principal_user_id UUID
        REFERENCES "user"(id) ON DELETE SET NULL,
    ADD CONSTRAINT agent_run_id_workspace_key UNIQUE (id, workspace_id),
    ADD CONSTRAINT agent_run_github_work_item_workspace_fkey
        FOREIGN KEY (github_work_item_id, workspace_id)
        REFERENCES github_work_item(id, workspace_id)
        ON DELETE SET NULL (github_work_item_id);

CREATE UNIQUE INDEX idx_agent_run_github_work_item_active
    ON agent_run(github_work_item_id)
    WHERE github_work_item_id IS NOT NULL
      AND status IN (
          'queued', 'preparing', 'running', 'validating', 'reviewing', 'publishing'
      );

CREATE TABLE github_webhook_delivery (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    installation_id BIGINT NOT NULL,
    delivery_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    action TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'received'
        CHECK (status IN ('received', 'processed')),
    outcome TEXT NOT NULL DEFAULT 'projected'
        CHECK (outcome IN (
            'projected', 'queued', 'active_run', 'ambiguous_agent', 'stale'
        )),
    work_item_id UUID,
    run_id UUID,
    sender_id BIGINT,
    sender_login TEXT NOT NULL DEFAULT '',
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    CONSTRAINT github_webhook_delivery_installation_workspace_fkey
        FOREIGN KEY (installation_id, workspace_id)
        REFERENCES github_installation(installation_id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT github_webhook_delivery_work_item_workspace_fkey
        FOREIGN KEY (work_item_id, workspace_id)
        REFERENCES github_work_item(id, workspace_id)
        ON DELETE SET NULL (work_item_id),
    CONSTRAINT github_webhook_delivery_run_workspace_fkey
        FOREIGN KEY (run_id, workspace_id)
        REFERENCES agent_run(id, workspace_id)
        ON DELETE SET NULL (run_id),
    UNIQUE (installation_id, delivery_id)
);

CREATE INDEX idx_github_webhook_delivery_workspace_received
    ON github_webhook_delivery(workspace_id, received_at DESC);
