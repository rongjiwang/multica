# Codex-First Overnight Workforce Design

**Status:** Approved design  
**Date:** 2026-07-13  
**Primary operator:** Repository owner  
**Related goal:** [Workbench Agent Engineering Goal](../../workbench-agent-engineering-goal.md)

## Executive Summary

Multica will become a personal, local-only control plane that lets one operator
delegate an explicit queue of GitHub Issues to two concurrent Codex workers.
Workers may inspect code, edit an isolated worktree, run validation, repair
failures, and prepare a draft pull request while the operator is unavailable.
They may not merge, deploy, close issues, alter protected paths, or make an
unapproved infrastructure change.

Codex is the execution kernel. Multica owns work intake, scheduling, repository
isolation, durable evidence, budgets, policy, GitHub publication, recovery, and
the morning review experience. Multica must consume documented Codex
capabilities rather than recreate sessions, model discovery, token accounting,
sandboxing, skills, MCP, hooks, review, or subagent orchestration.

GitHub Issues are the canonical work items. Applying `multica:ready` is the
explicit delegation action. Multica stores a read-only issue projection and a
durable run ledger, then reports progress back through one status comment,
status labels, and a linked draft pull request.

## Problem Statement

The operator wants Multica to act as multiple copies of their engineering
capacity and continue useful work overnight. The current system proves that a
board task can reach a local Codex runtime and produce artifacts, but the path
still exposes too much custom runtime behavior and does not yet provide the
reliability, attribution, recovery, or GitHub-native workflow required for
unattended operation.

The target is not unrestricted autonomy. It is bounded delegation with enough
evidence that the operator can understand and review every result the next
morning.

## Approved Decisions

| Area | Decision |
| --- | --- |
| Product boundary | Personal/internal Codex-first control plane |
| Execution location | Current local machine only |
| Work intake | Explicit GitHub Issue queue |
| Trigger | Apply `multica:ready` to a GitHub Issue |
| Concurrency | Two top-level Codex workers |
| Publication | Branch push and draft PR allowed |
| Forbidden actions | Merge, deploy, issue closure, protected-path edits, unapproved infrastructure changes |
| Canonical issue | GitHub Issue |
| Agent engine | Codex app-server |
| Authentication principal | Operator's Codex and GitHub identities |
| Delegation | Named Multica agent with stable identity and versioned instructions |
| Attempt limit | Three implementation attempts per run |
| Review | Mandatory Codex review after validation |
| Memory | Thread continuity plus repository instructions and skills; no separate Multica AI memory |
| Provider strategy | Codex first; other providers remain in maintenance mode |

## Goals

- Run two explicitly approved GitHub Issues concurrently on one local machine.
- Use Codex-native threads, turns, events, usage, review, permissions, skills,
  hooks, MCP, and eventually subagents.
- Produce validated, evidence-backed draft pull requests without unattended
  merge or deployment.
- Recover safely from Codex, daemon, network, and machine interruptions.
- Attribute every action to the authorizing user, delegated agent, Codex
  thread or subagent, and local runtime.
- Give the operator a concise morning digest of completed, blocked, failed,
  and still-running work.
- Contain Codex protocol changes inside one versioned adapter.

## Non-Goals

- General-purpose project management or a replacement GitHub Issue editor.
- Equal feature development across every supported coding-agent provider.
- Automatic issue selection, prioritization, creation, merge, or deployment.
- Cloud execution or cloud failover in the first design.
- A second AI memory system owned by Multica.
- Separate GitHub accounts or long-lived credentials for each agent.
- Unattended changes to secrets, credentials, payments, authentication, or
  infrastructure configuration.

## Product Principles

1. **GitHub owns work intent.** GitHub Issues remain the human-facing source of
   truth for title, description, labels, comments, and closure.
2. **Codex owns engineering execution.** Multica does not rebuild the Codex
   agent loop.
3. **Multica owns delegation and evidence.** Queue eligibility, policy,
   budgets, state, recovery, and publication are durable platform concerns.
4. **External effects are controlled.** Codex requests publication; Multica
   performs and records it.
5. **Every run is inspectable.** Agent prose is not a substitute for command
   results, diffs, GitHub readback, or policy decisions.
6. **Unknown means stop.** Incompatible versions, ambiguous Git state,
   unexpected permissions, and exhausted budgets become `Needs You`.
7. **One issue, one durable conversation.** Follow-up work continues or forks
   the linked Codex thread instead of rebuilding context from scratch.

## Target Architecture

```text
GitHub Issue + multica:ready
              |
              v
Existing GitHub App webhook and reconciliation
              |
              v
Read-only work-item projection
              |
              v
Durable ready queue
              |
              v
Two-slot scheduler and worker supervisor
              |
              v
Isolated worktree + run policy
              |
              v
Codex app-server process
              |
              v
Generated Codex protocol adapter
              |
              v
Durable run ledger and outbox
          /                 \
         v                   v
Live console          Controlled publisher
and morning digest    -> branch -> draft PR
```

## Module Responsibilities

### GitHub Work Intake Module

- Extends the existing GitHub App installation and webhook implementation.
- Receives `issues`, `issue_comment`, `pull_request`, and `check_suite` events.
- Verifies webhook signatures before parsing event content.
- Treats `multica:ready` as the explicit delegation trigger.
- Verifies that the triggering actor is the configured operator or a trusted
  repository member.
- Stores a read-only issue projection and an immutable run-start snapshot.
- Reconciles missed events after startup and periodically while online.

### Ready Queue Module

- Contains only explicitly delegated GitHub Issues.
- Prevents concurrent active runs for the same issue.
- Maintains priority and enqueue time without becoming a second issue editor.
- Stops admitting work when pause-all, authentication, compatibility, machine,
  or budget checks fail.

### Two-Slot Scheduler Module

- Owns two fixed top-level worker slots.
- Uses renewable leases and heartbeats.
- Claims one eligible run per free slot.
- Applies Codex account and local-machine backpressure.
- Releases a slot only after terminal state and artifact reconciliation.

### Worker Supervisor Module

- Creates and cleans isolated worktrees.
- Starts one app-server process per active top-level run.
- Records process, worktree, branch, base commit, and Codex thread identifiers.
- Interrupts, terminates, resumes, or reclaims work through documented state
  transitions.
- Cleans orphaned processes before reclaiming stale leases.

### Codex Adapter Module

- Is the only Multica module that understands Codex app-server JSON-RPC.
- Uses generated protocol contracts for a tested Codex CLI version.
- Maps Codex events to stable Multica run events.
- Exposes capability and compatibility status to the scheduler.
- Does not expose Codex-specific payloads to core scheduling or UI modules.

### Run Ledger Module

- Appends immutable lifecycle and evidence events.
- Stores current state as a projection of the event history.
- Records attempts, validations, review findings, usage, policy decisions,
  artifacts, and failure classifications.
- Persists events before broadcasting them to clients.
- Supports replay after reconnect or daemon restart.

### Controlled Publisher Module

- Owns GitHub credentials and all publication side effects.
- Announces the intended push in the issue timeline before pushing.
- Creates the provenance-bearing commit, pushes the branch, opens a draft PR,
  and confirms each effect through GitHub readback.
- Uses idempotency keys so a retry cannot create duplicate comments, branches,
  or pull requests.
- Has no merge, deployment, or issue-closure capability.

### Operator Console Module

- Shows the explicit queue, two worker slots, live run evidence, required
  decisions, and morning digest.
- Uses stable Multica run events rather than raw provider payloads.
- Provides pause-all, stop-after-current, cancel, retry, and requeue actions.

## Core Domain Model

### GitHub Work Item Projection

The projection identifies the canonical issue without replacing it:

- GitHub installation ID.
- Repository ID, owner, and name.
- Issue node ID and number.
- Current title, body, labels, author, assignees, and URL.
- Source update timestamp.
- Last reconciled GitHub event.

The immutable run-start snapshot additionally stores the exact issue content,
trusted comments, base branch, and repository commit used to start a run.

### Agent Profile

- Stable agent ID and display name.
- Role such as `Builder`, `Reviewer`, or `Investigator`.
- Versioned instructions and selected skills.
- Codex model and reasoning configuration.
- Allowed repositories and run policy profile.

### Agent Run

- Run ID and linked GitHub work item.
- Authorizing principal and delegated agent.
- Current state and state version.
- Worker slot, runtime, worktree, branch, and base commit.
- Codex thread ID and active turn ID.
- Budget, attempt count, timestamps, and terminal reason.

### Run Attempt

- Attempt number from one through three.
- Codex turn or turn sequence.
- Starting and ending commit.
- Validation and review evidence.
- Repair reason and outcome.

### Run Event

Each event contains:

- Event ID and run ID.
- Monotonic run sequence.
- Event type and timestamp.
- Principal user ID.
- Delegated agent ID and run-instance ID.
- Codex thread, turn, and optional subagent thread ID.
- Runtime and worker-slot ID.
- Policy decision reference.
- Redacted structured payload.

### Artifact

Artifacts include the worktree, diff, branch, commit, draft PR, check suites,
validation report, review report, and final structured report.

### Policy Decision

A decision records the requested action, matching rule, outcome (`allow`,
`deny`, or `require_approval`), principal, agent, and evidence.

## Codex Integration Contract

### Process Topology

- Each active top-level run owns one local app-server process.
- Two scheduler slots permit at most two active app-server processes.
- Process termination cannot terminate or corrupt the other active run.
- The saved Codex thread ID provides conversation continuity across process
  restarts.

### Lifecycle Mapping

- One GitHub Issue maps to one persistent Codex thread.
- A Multica attempt contains one or more Codex turns.
- Review uses Codex's native review capability in read-only mode.
- A human follow-up continues the thread or explicitly forks it when the prior
  approach should remain unchanged.
- Native Codex subagents stay below the parent run and appear as attributed
  child activity, not separate queue items.

### Native Capabilities

| Codex capability | Multica use |
| --- | --- |
| Thread start, resume, fork, read | Persistent issue conversation |
| Turn start, steer, interrupt | Run, feedback, and cancellation |
| Streamed item and turn events | Stable run-event projection |
| Generated app-server schemas | Typed compatibility contract |
| Model list and capabilities | Dynamic model selection |
| Token-usage notifications | Per-run budget enforcement |
| Account and rate-limit status | Queue admission and backpressure |
| Sandbox and permission requests | Bounded local execution |
| `AGENTS.md` and skills | Durable project and workflow guidance |
| MCP | Structured Multica context and actions |
| Hooks | Deterministic lifecycle enforcement where appropriate |
| Native review | Post-validation quality gate |
| Native subagents | Inner task parallelism after compatibility validation |

### Configuration

- Codex owns authentication and its native home directory.
- Multica does not copy, parse, refresh, or log Codex credentials.
- Project conventions live in `AGENTS.md` and trusted project configuration.
- Reusable workflows live in Codex skills.
- Multica context and status actions use a small MCP server with typed tools.
- Per-run settings use documented app-server fields for working directory,
  model, reasoning effort, sandbox, and approval behavior.
- Cross-task automatic memory remains disabled initially. Multica does not
  replace it with another AI memory store.

### Compatibility

- Multica detects `codex --version` before queue admission.
- A checked-in compatibility manifest names supported versions and features.
- Protocol types are generated from `codex app-server generate-json-schema`.
- Contract tests compare the installed schema with the supported protocol.
- Stable methods are used by default. Experimental methods require an explicit
  capability flag and a passing compatibility test.
- Unknown or incompatible versions pause the queue; Multica never guesses.
- Model names are discovered, not hard-coded.
- Latest-Codex compatibility runs on a schedule without changing production
  compatibility automatically.

## GitHub Issue Workflow

### Trigger and State

1. The operator creates or refines a GitHub Issue.
2. Acceptance criteria and expected validation are included in the issue.
3. An optional `multica:agent/<name>` label selects the agent profile.
4. Applying `multica:ready` delegates the issue.
5. Multica snapshots the issue and replaces the trigger with
   `multica:queued`.
6. Claim changes the status to `multica:running`.
7. Terminal state becomes `multica:review-ready`, `multica:needs-you`, or
   `multica:failed`.

Only one Multica status label is active at a time.

### GitHub Status Comment

Multica creates one issue status comment and edits it throughout the run. It
contains run state, delegated agent, current phase, validation, usage, blocker
details, branch, and draft PR. This prevents progress-comment spam.

### Webhook and Reconciliation

- Existing GitHub App webhooks are the low-latency path.
- Webhook signatures are verified before work is enqueued.
- Delivery IDs are deduplicated.
- Startup and periodic outbound reconciliation recover missed deliveries.
- Reconciliation is authoritative because GitHub does not automatically
  redeliver every failed webhook delivery.

### Draft Pull Request

- Branch format: `multica/issue-<number>-<slug>`.
- PRs are always created as drafts.
- The PR body uses `Refs #<number>`, never a closing keyword.
- The body includes acceptance criteria, validation, review, risk, provenance,
  changed files, and the Multica run link.
- GitHub readback confirms branch and PR state before the run completes.
- Multica never closes the issue or marks the PR ready for review.

## Delegated Identity and Attribution

### Identity Model

- **Principal:** the operator who authorized the work.
- **Delegate:** the stable Multica agent profile assigned to the issue.
- **Executor:** the Codex thread, turn, subagent, and local worker process.

Every meaningful action records all three.

### Authentication

- Codex uses the operator's existing Codex account and quota.
- GitHub read reconciliation may use a short-lived installation token.
- Attribution-sensitive GitHub writes use a refreshable user access token so
  GitHub displays the operator identity with the Multica App badge.
- Tokens stay inside the controlled publisher and never enter prompts,
  worktrees, command arguments, or logs.
- Failed refresh, revocation, or changed permissions pauses publication and
  moves the run to `Needs You`.

### Provenance

Commits use the operator's configured Git identity and include:

```text
Delegated-To: <agent-id>
Multica-Run-ID: <run-id>
Codex-Thread-ID: <thread-id>
GitHub-Issue: <owner>/<repo>#<number>
```

The draft PR separately identifies the authorizing operator, builder,
reviewer, Multica run, and Codex thread. The run timeline groups events by
agent and nests subagent activity under its parent. Multica does not create
separate GitHub users or credentials for agents.

## Unattended Run State Machine

```text
queued
  -> preparing
  -> running
  -> validating
  -> reviewing
  -> publishing
  -> review_ready

Any non-terminal state may transition to:
needs_you | failed | cancelled
```

### Queue Admission

Before using a worker slot, Multica verifies:

- The issue is still explicitly delegated.
- No active run exists for the issue.
- GitHub and repository access are healthy.
- The Codex version and account are supported.
- Usage capacity and run budgets permit work.
- Validation requirements are available.
- The requested work does not require a forbidden path or action.

### Preparation

- Snapshot the GitHub Issue and trusted comments.
- Create the isolated branch and worktree.
- Build the policy envelope and definition of done.
- Start app-server and start or resume the linked thread.
- Record all configuration, identity, and base-commit versions.

### Implementation, Validation, and Repair

- Codex works only inside the assigned worktree and sandbox.
- Validation is executed and recorded as command evidence.
- Failed validation returns evidence to the same thread for a repair turn.
- A run receives at most three implementation attempts.
- Tests may not be disabled, weakened, or bypassed.
- Documentation-only profiles must record why normal test commands do not
  apply and still run relevant static validation.

### Review

- Passing validation starts native Codex review in read-only mode.
- Critical review findings return to implementation and consume another
  attempt when code changes are required.
- Every repair is followed by full applicable validation and another review.
- Review evidence is attributed to the `Reviewer` role separately from the
  builder report.

### Publication

1. Announce the intended push in the issue status timeline.
2. Create the provenance-bearing commit.
3. Push the isolated branch.
4. Open the draft PR.
5. Confirm branch and PR state through GitHub readback.
6. Set `multica:review-ready`.
7. Release the worker slot.

## Policy Envelope

The initial policy permits:

- Reading repository and issue context.
- Editing files inside the isolated worktree except protected paths.
- Running repository-defined validation commands.
- Using approved MCP tools and scoped network destinations.
- Creating local commits.
- Requesting controlled publication.

The initial policy denies unattended:

- Merge, deployment, release, or issue closure.
- Writes to `.env`, `.env.*`, `auth/`, `payments/`, `secrets/`, or
  `credentials/`.
- Infrastructure configuration changes without explicit approval.
- Test disabling or validation bypass.
- Unscoped credential, filesystem, or network access.
- Work selected or created by an agent rather than explicitly queued.

Unexpected approval requests do not wait indefinitely. They become durable
`Needs You` decisions.

## Failure Classification and Recovery

| Failure | Response |
| --- | --- |
| Codex process crash | Restart app-server and resume the saved thread when safe |
| Daemon restart | Reconcile leases, worktrees, processes, GitHub state, and outbox |
| Network interruption | Bounded retry with exponential backoff and jitter |
| Validation failure | Repair turn, up to the three-attempt limit |
| Review finding | Repair, validate, and review again |
| Authentication or permission failure | `Needs You`; no identity fallback for writes |
| Unsupported Codex version | Pause queue with an actionable compatibility message |
| Rate or budget exhaustion | Stop admitting work and preserve active evidence |
| Ambiguous Git state or conflict | Repair only when deterministic; otherwise `Needs You` |
| Policy denial | Record denial and stop the affected action |
| Machine sleep or power-off | Work stops; reconcile after the daemon returns |

The daemon warns when local sleep settings prevent overnight execution but
does not silently modify operating-system settings.

## Operator Experience

### Before Sleeping

The operator prepares GitHub Issues, applies `multica:ready`, and checks a
readiness panel containing:

- Daemon and local-machine health.
- Sleep-risk warning.
- Codex version, authentication, model availability, and usage capacity.
- GitHub authorization and repository access.
- Worker-slot availability.
- Ready issues and missing prerequisites.

### Live Console

- Compact queue based on canonical GitHub Issues.
- Two fixed worker slots.
- Current issue, agent, phase, elapsed time, and usage.
- Validation and review status.
- Pause-all, stop-after-current, and cancel controls.

### Run Detail

- Canonical issue and immutable starting snapshot.
- Principal, agent, Codex thread, subagent, runtime, and worker slot.
- Definition of done and current state.
- Chronological event timeline grouped by agent.
- Commands, file changes, validation, review, and attempts.
- Usage, elapsed time, budget, artifacts, and failure evidence.
- Safe retry and requeue actions.

### Morning Digest

The digest answers:

1. What finished?
2. What needs a decision?
3. What failed and why?
4. What did each agent consume and contribute?

It summarizes draft PRs, validation, review, blockers, failures, active work,
per-agent contributions, token usage, elapsed time, retries, and intervention
rate.

## Metrics

The initial measurable outcomes are:

- Explicit issues queued.
- Runs started and completed.
- Draft PRs produced.
- Validation pass rate.
- Codex review pass rate.
- PR acceptance and rework rate.
- `Needs You` and failure rate by reason.
- Attempts per successful run.
- Human intervention rate.
- Time from ready label to draft PR.
- Input, cached input, reasoning, and output token usage.
- Per-agent, per-repository, and per-issue usage.

## Migration Plan

### Phase 0: Safe Baseline

- Work in an isolated implementation worktree based on the intended upstream
  commit.
- Preserve the current dirty checkout and unrelated changes.
- Capture the current Workbench and Codex smoke behavior.
- Add characterization tests before replacing behavior.

### Phase 1: Codex Adapter

- Separate process supervision, generated protocol, transport, event mapping,
  and compatibility checks.
- Adopt native token-usage and model-capability events.
- Remove fuzzy parsing and session-log scanning only after equivalent contract
  coverage passes.

### Phase 2: One Vertical Workflow

Deliver one complete one-worker path:

```text
GitHub Issue -> ready label -> queue -> worktree -> Codex -> validation
-> review -> controlled publication -> draft PR -> status comment
```

Enable the second worker only after this path is reliable.

### Phase 3: Durability and Recovery

- Durable ledger and outbox.
- Leases, heartbeat, restart reconciliation, and thread resume.
- Three-attempt enforcement and emergency controls.

### Phase 4: Delegated Identity

- GitHub user authorization and secure refresh.
- Principal, delegate, executor, and artifact attribution.
- Commit and PR provenance.

### Phase 5: Operator Experience

- Replace the parallel no-auth Workbench model with canonical run APIs.
- Build queue, worker slots, run detail, decisions, and morning digest.
- Remove demo-specific backend paths only after behavior reaches parity.

### Phase 6: Codex Expansion

- Enable native subagents after descendant lifecycle tests pass.
- Adopt stable permission profiles, hooks, skills, and plugin packaging.
- Keep non-Codex adapters in maintenance mode.

## Verification Strategy

### Unit Tests

- State transitions and attempt limits.
- Queue eligibility and actor authorization.
- Policy decisions and protected paths.
- Event attribution and redaction.
- Idempotency keys and outbox transitions.
- GitHub label, status-comment, branch, and PR projections.

### Contract Tests

- Generated Codex app-server schema matches the supported manifest.
- Required stable methods and notifications remain present.
- Experimental capability use fails closed when unavailable.
- GitHub webhook fixtures cover issue, comment, PR, check, installation, and
  duplicate-delivery behavior.

### Integration Tests

- Fake app-server drives start, progress, usage, approval, validation,
  interruption, completion, and malformed-event cases.
- Fake GitHub API drives token expiry, rate limits, duplicate responses, and
  partial publication failures.
- Database tests prove event and outbox durability.

### End-to-End Tests

- Opt-in real Codex test from GitHub Issue to draft PR.
- Two concurrent issues with separate worktrees and threads.
- Daemon termination and restart during active work.
- Codex process crash and safe thread resume.
- Network loss during publication without duplicate artifacts.
- Forbidden-path attempt resulting in `Needs You`.
- Three failed validations resulting in terminal failure.

### Security Tests

- Untrusted issue content cannot grant permissions or trigger publication.
- Untrusted commenters cannot enqueue or steer work.
- Credentials never appear in prompts, worktrees, command arguments, events,
  comments, PR bodies, or logs.
- Protected paths and infrastructure changes fail closed.
- No API path can merge, deploy, close an issue, or mark a PR ready.

## First Milestone Acceptance Criteria

- Two explicitly labeled GitHub Issues can run concurrently.
- Each run uses a separate worktree, branch, app-server process, and Codex
  thread.
- Each successful run produces validation and review evidence plus one draft
  PR.
- Daemon restart loses no accepted event and creates no duplicate artifact.
- Validation receives no more than three implementation attempts.
- A forbidden or unexpected action becomes `Needs You`.
- Every action identifies the principal, delegated agent, and executor.
- Credentials are absent from prompts, worktrees, arguments, and logs.
- No run can merge, deploy, close an issue, mark a PR ready, or modify a
  protected path.
- The morning digest accurately reports completed, blocked, failed, and active
  work, including usage and agent contributions.

## Deferred Work

The following work is intentionally deferred rather than unresolved:

- Cloud execution and failover.
- Autonomous backlog selection or issue creation.
- More than two top-level workers.
- Automatic merge, deployment, or issue closure.
- Cross-task Codex memory.
- Equal feature expansion for non-Codex providers.
- Public multi-tenant product requirements.

## References

- [Codex App Server](https://learn.chatgpt.com/docs/app-server)
- [Codex SDK](https://learn.chatgpt.com/docs/codex-sdk)
- [GitHub App permissions](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app)
- [GitHub App authorization](https://docs.github.com/en/apps/using-github-apps/authorizing-github-apps)
- [GitHub webhook handling](https://docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries)
- [GitHub pull request API](https://docs.github.com/en/rest/pulls/pulls)
