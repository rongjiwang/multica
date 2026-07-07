# Workbench Local Operator Runbook

This runbook covers the no-auth local Workbench path at `/workbench`. It is for
operator confidence while the Workbench prototype stays local-only.

## Start

```bash
pnpm dev:workbench
```

The launcher prints the actual frontend and backend ports. Preferred defaults:

- Frontend: `http://localhost:13000/workbench`
- Backend: `http://localhost:18080`
- Managed repo: `/home/kwang/projects/demo-repository`

## Doctor

Run the doctor after startup and before a real Codex smoke:

```bash
pnpm doctor:workbench
```

For machine-readable output:

```bash
pnpm doctor:workbench -- --json
```

The doctor checks:

- backend reachability
- local Multica profile presence
- PAT presence without printing the token
- profile workspace binding
- profile backend URL alignment
- online Codex runtime registration
- managed repo directory, remote, binding, branch, dirty state, and runtime readiness

## Common Repairs

### Backend Unreachable

Start or restart the local stack:

```bash
pnpm dev:workbench
```

If the launcher picked non-default ports, rerun doctor with:

```bash
WORKBENCH_BACKEND_PORT=<port> pnpm doctor:workbench
```

### Codex Runtime Offline

Check the local daemon state:

```bash
multica daemon status --profile local
```

Restart it:

```bash
multica daemon restart --profile local
```

If it stops immediately, inspect:

```bash
tail -n 120 ~/.multica/profiles/local/daemon.log
```

Typical causes are an invalid PAT, profile pointing at the wrong backend URL,
or a missing workspace binding.

### Invalid Local Token

Create a fresh local PAT through the running backend, then save it through the
CLI profile flow:

```bash
multica --profile local --server-url http://localhost:18080 login --token <PAT>
```

Do not hand-edit the token into docs, scripts, or command history where it will
be committed.

### Missing Workspace Binding

Create or select a local workspace, then bind the profile:

```bash
multica --profile local --server-url http://localhost:18080 workspace list
multica --profile local --server-url http://localhost:18080 workspace switch <workspace-id-or-slug>
```

Restart the daemon after switching:

```bash
multica daemon restart --profile local
```

### Dirty Managed Repo

The managed project repo is the workload checkout, not this Multica control
plane repo. Default:

```bash
/home/kwang/projects/demo-repository
```

Resolve or intentionally isolate dirty state before starting a real run. The
dirty checkout override is only for local smoke/debug runs where the operator
understands the risk.

### Repo Checkout Allowlist

Workbench dispatch binds each real Codex smoke ticket to a normal Multica
project resource:

```text
issue -> project -> project_resource(resource_type=github_repo)
```

The daemon claim response must include that repo in `task.repos`. That is what
lets the local daemon register the repo as task-scoped before the agent calls
`multica repo checkout`. If daemon logs still show `repo is not configured for
this workspace`, inspect the task's project resources rather than only the
filesystem checkout.

### External PR Check Warnings

Run detail separates required Workbench validation from downstream repository
checks that need human review. For example, the demo repository's `Proof HTML`
check can pass while its `Auto Assign` workflow fails on a pull request because
that workflow uses an issue-context action. Treat that as an external PR check
warning, not a failed Workbench orchestration run, when the Workbench policy
gates for repo binding, isolated worktree, PR artifact, validation evidence,
and token usage are present.

## Smoke Gates

Non-Codex UI/API smoke:

```bash
WORKBENCH_FRONTEND_PORT=13000 pnpm smoke:workbench
```

Real board-ticket Codex smoke:

```bash
WORKBENCH_FRONTEND_PORT=13000 WORKBENCH_SMOKE_START_CODEX=1 pnpm smoke:workbench
```

The real smoke must show:

- Workbench preflight ready
- Codex runtime online
- board ticket created
- queue task started
- run detail drawer available
- lifecycle evidence through completion
- artifacts including worktree and PR
- validation evidence
- token usage
- policy gates

## Ticket Lifecycle

Default board lifecycle:

1. Ready
2. Assigned
3. Running
4. Review
5. Done
6. Archived

Durable tickets should be archived instead of deleted. Archive hides the card
from the default board but keeps issue, run, artifact, usage, and policy
evidence inspectable.
