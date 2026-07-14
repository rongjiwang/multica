# GitHub Issue Intake

## Current Capability

Multica accepts signed GitHub `issues` webhooks from connected GitHub App
installations. When a trusted repository user applies `multica:ready`, Multica
stores the current issue projection and creates one durable queued run.

The queue record is local. This slice only creates that queued run: it does not
start Codex, change GitHub labels, post comments, create branches, push commits,
or open pull requests.

## Admission Rules

- The webhook HMAC signature must be valid.
- `X-GitHub-Delivery` is required.
- The installation must already be connected to a Multica workspace.
- Only an `issues.labeled` event applying `multica:ready` creates a run.
- Zero or one `multica:agent/<name>` label is accepted.
- Multiple different agent labels are recorded as ambiguous and do not queue.
- Replaying one delivery, or applying the ready label again while a run is
  active, cannot create a second active run for the same issue.

## Canonical Data

GitHub remains canonical for the issue title, body, labels, assignees, state,
and URL. `github_work_item` is a read-only local projection.
`agent_run.work_packet` is the immutable authorization and issue-snapshot
record captured when the issue enters the queue.

## Safety Boundary

No outbound GitHub write occurs in this slice. Publication remains disabled
pending user-token attribution, policy checks, an idempotent outbox, and
GitHub readback.

## Verification

Use an isolated local worktree database only. From the worktree root:

```bash
cd server
: "${DATABASE_URL:?DATABASE_URL must already point to the isolated local worktree database}"
go test -v ./internal/handler -run 'TestGitHubIssue|TestHandleGitHubIssueEvent|TestRequestedGitHubAgent' -count=1
```

The output must list and pass the named tests. `database not reachable` means
the handler harness skipped, so it is not valid verification. Do not rely on
an `.env.worktree` file or allow this command to fall back to the main Multica
database.
