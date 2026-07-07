# Agentic Workbench Prototype

The workbench prototype is a no-auth local route for validating an agent-first
project board without entering the normal authenticated app.

For the next product milestone, see
[`workbench-agent-engineering-goal.md`](./workbench-agent-engineering-goal.md).
For local setup, preflight repair, and smoke gates, see
[`workbench-local-operator-runbook.md`](./workbench-local-operator-runbook.md).

## Current Status

The local Workbench route has a durable run-detail slice for real Codex runs.
It can show lifecycle events, repo/worktree evidence, PR artifacts, validation
evidence, external-check warnings, final report text, token usage, and local
policy gates. The route is still intentionally local and no-auth; production
workspace-scoped APIs, GitHub App synchronization, full policy enforcement, and
workflow templates remain future work.

## Run Locally

```bash
pnpm dev:workbench
```

Preferred ports:

- Frontend: `http://localhost:13000/workbench`
- Backend: `http://localhost:18080`
- Managed project repo: `/home/kwang/projects/demo-repository`
- Managed GitHub repo: `https://github.com/GTLAW-PlatOps/demo-repository`
- Smoke check: `WORKBENCH_FRONTEND_PORT=13000 pnpm smoke:workbench`
- Doctor check: `pnpm doctor:workbench`
- Real board-task start smoke:
  `WORKBENCH_FRONTEND_PORT=13000 WORKBENCH_SMOKE_START_CODEX=1 pnpm smoke:workbench`
- Real local Codex dispatch smoke:
  `WORKBENCH_FRONTEND_PORT=13000 WORKBENCH_SMOKE_DISPATCH_CODEX=1 pnpm smoke:workbench`

If either preferred port is occupied, the launcher automatically picks the next
free port in the workbench range and prints the exact URL and smoke command. To
pin ports:

```bash
WORKBENCH_FRONTEND_PORT=13010 WORKBENCH_BACKEND_PORT=18090 pnpm dev:workbench
```

To test against a different workload repo, override:

```bash
WORKBENCH_PROJECT_REPO_PATH=/path/to/repo \
WORKBENCH_PROJECT_REPO_URL=https://github.com/org/repo \
pnpm dev:workbench
```

Open `/workbench` directly. The root URL (`/`) belongs to the normal Multica app
and may redirect into an authenticated workspace route.

## Scope

- Demo board data comes from `GET /api/demo/agent-board`.
- Local runtime readiness comes from
  `GET /api/demo/agent-board/local-runtime`, which reads the backend
  `agent_runtime` table and shows whether a local Codex daemon runtime is
  registered.
- Repo integration readiness comes from
  `GET /api/demo/agent-board/repo-health`, which checks the backend-visible
  managed project checkout, origin GitHub remote, configured repo binding,
  branch/SHA, working-tree state, and local Codex runtime readiness. The local
  default is `/home/kwang/projects/demo-repository`, not the Multica control
  plane repo.
- Dragging a card into `Running` calls
  `POST /api/demo/agent-board/tasks/{id}/start-codex`. That creates a real
  issue, enqueues a real Codex daemon task, links the issue id/key and queue
  task id back onto the board card, and records a visible activity event.
- `Dispatch Codex run` calls `POST /api/demo/agent-board/dispatch-codex`.
  That creates a real issue assigned to an active agent on the online Codex
  runtime and enqueues a real `agent_task_queue` row for the local daemon to
  claim.
- `New ticket` calls `POST /api/demo/agent-board/tasks`.
- Card moves outside the `Running` start transition call
  `POST /api/demo/agent-board/tasks/{id}/move`.
- Human gate buttons call backend demo mutation endpoints.
- The route intentionally bypasses auth only for `/workbench`.
- State is in-memory demo state. It persists across reloads while the local
  backend process is running, then resets when the backend restarts.
- The regular smoke avoids real Codex dispatch. Set
  `WORKBENCH_SMOKE_START_CODEX=1` to validate the drag-to-Running board start
  path, or `WORKBENCH_SMOKE_DISPATCH_CODEX=1` to validate the header dispatch
  path. Both opt-in modes enqueue real local daemon work and can consume local
  Codex account tokens.
