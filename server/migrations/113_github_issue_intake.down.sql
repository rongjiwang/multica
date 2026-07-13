DROP TABLE IF EXISTS github_webhook_delivery;
DROP INDEX IF EXISTS idx_agent_run_github_work_item_active;

ALTER TABLE agent_run
    DROP CONSTRAINT IF EXISTS agent_run_github_work_item_workspace_fkey,
    DROP CONSTRAINT IF EXISTS agent_run_id_workspace_key,
    DROP COLUMN IF EXISTS principal_user_id,
    DROP COLUMN IF EXISTS github_work_item_id;

DROP TABLE IF EXISTS github_work_item;

ALTER TABLE github_installation
    DROP CONSTRAINT IF EXISTS github_installation_installation_workspace_key;
