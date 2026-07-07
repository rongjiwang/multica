# Workbench Agent Engineering Goal

## Goal

Every Multica Workbench agent run should be inspectable, governed,
reproducible, and measurable.

This is the next product milestone after proving that a local board ticket can
dispatch Codex, mutate a managed repo, push a branch, and open a draft GitHub
PR. The next phase is about turning that execution path into an enterprise-grade
agent engineering harness.

## Why This Matters

The successful local proof showed that the backend execution path works:

- A board ticket can create a backend issue.
- A local Codex runtime can claim the task.
- The agent can use an isolated worktree.
- The agent can create a commit, push a branch, and open a draft PR.
- Multica can record task status and token usage.

The remaining gap is operator confidence. A human operator should not need SQL
queries, backend logs, or external GitHub inspection to understand what an agent
did, whether it followed policy, how much it cost, and what artifact it
produced.

## Product Principle

Treat every agent as a governed engineering worker, not as a chat model attached
to a ticket.

Each run should have a deterministic work packet before execution:

```text
ticket intent
repo binding
branch and worktree policy
allowed tools
forbidden actions
budget and token cap
definition of done
validation commands
PR policy
escalation rules
required final report
```

That packet is the contract between the board, backend, runner, Codex runtime,
GitHub, and reviewer.

## Target Architecture

```text
Workbench board
  -> Task and run API
  -> Durable agent run ledger
  -> Policy engine
  -> Local or cloud runner
  -> Codex app server
  -> Managed repo worktree
  -> GitHub App, PRs, and checks
  -> Event stream back to UI
  -> Usage and audit records
```

## Core Domain Model

| Entity | Purpose |
| --- | --- |
| Ticket | Human-facing unit of work on the project board. |
| Agent run | One execution attempt against a ticket. |
| Run event | Immutable event such as queued, claimed, tool call, file change, commit, push, PR opened, failed, or completed. |
| Artifact | Branch, commit, PR, check run, changed file set, log, or generated report. |
| Usage record | Token and cost accounting tied to a run. |
| Policy decision | Allow, deny, warn, or require approval for a run action. |
| Approval gate | Human or automated checkpoint before sensitive actions. |

## Harness-Style Engineering Practices

Use Harness-style DevOps practices as the reference model for agent workflows:

- Pipeline definitions should be versioned and reviewable.
- Policy-as-code should govern risky actions.
- RBAC should separate who can request, approve, execute, and merge work.
- Secrets should be scoped and masked.
- Logs, artifacts, and decisions should be auditable.
- Quality gates should be explicit before promotion or completion.

References:

- Harness Policy as Code overview:
  <https://developer.harness.io/docs/platform/governance/policy-as-code/harness-governance-overview>
- Harness CD best practices:
  <https://developer.harness.io/docs/continuous-delivery/cd-best-practices>
- Harness CI best practices:
  <https://www.harness.io/blog/continuous-integration-best-practices>

## Maturity Ladder

| Level | Capability | Status |
| --- | --- | --- |
| 1 | Agent can run from a board ticket. | Proven locally. |
| 2 | Agent can create a branch and draft PR. | Proven locally. |
| 3 | Agent actions are observable in the UI. | Proven in the local Workbench run-detail slice. |
| 4 | Agent runs are controlled by policy gates. | Early local policy gates visible; enforcement is partial. |
| 5 | Agent runs have budgets, audit trails, approvals, and usage views. | Early per-run usage and ledger exist; aggregation and budget enforcement are planned. |
| 6 | Agent workflows are reusable pipeline templates. | Planned. |
| 7 | The system evaluates which harness patterns improve success rate. | Long-term. |

Current assessment: Level 3 is locally proven. The prototype is entering early
Level 4/5 for the no-auth local Workbench boundary, but production-grade policy
enforcement, authenticated APIs, GitHub App synchronization, reusable workflow
templates, and evaluation metrics remain open.

## Current Local Slice

As of the latest local Workbench implementation, a Workbench ticket can start a
real Codex run and expose the run from the UI/API with:

- queued, initializing, initialized, claimed, started, repo action, PR, review,
  and completion lifecycle evidence
- linked backend issue, agent, and runtime
- managed repo binding and isolated worktree path
- PR artifact, validation evidence, final report, and downstream check warnings
- per-run token usage
- local policy gates for initializer readiness, repo binding, isolated worktree,
  PR artifact, validation evidence, and external-check review
- a read-only `pnpm doctor:workbench` preflight and operator runbook

This slice intentionally remains local and no-auth. It is a durable run-detail
prototype, not the final authenticated Workbench API.

## Remaining Product Gaps

- Move the demo/no-auth board APIs toward production-shaped, workspace-scoped
  Workbench APIs.
- Add direct event writers at queue, daemon, repo, GitHub, validation, usage,
  and policy boundaries instead of relying primarily on derived evidence.
- Sync GitHub PR state, check runs, comments, and reviews through a GitHub App
  and webhooks rather than local runtime behavior alone.
- Enforce all initial policy gates centrally, including protected branches,
  secrets and credential files, token and time budgets, and approval gates.
- Add failure and retry controls to the run detail experience.
- Add estimated cost, budget status, per-agent and per-repo usage aggregation,
  success rate, PR acceptance rate, rework rate, elapsed time, and intervention
  rate.
- Define reusable workflow templates for docs changes, bug fixes, test fixes,
  dependency updates, repo maintenance, investigations, and review responses.

## Required User Experience

### Ticket Detail Drawer

Each ticket should expose a run detail drawer with:

- Current run state.
- Linked backend issue.
- Assigned agent and runtime.
- Managed repo binding.
- Branch and worktree path.
- PR link and PR state.
- Changed files.
- Validation commands and results.
- Token usage.
- Final agent report.
- Failure reason and retry controls.

### Run Timeline

The UI should show a chronological run timeline:

- Created.
- Queued.
- Claimed by runtime.
- Started.
- Tool call.
- File read.
- File write.
- Validation started.
- Validation passed or failed.
- Commit created.
- Branch pushed.
- PR opened.
- Comment posted.
- Issue moved to review.
- Completed or failed.

### Usage Panel

Each run should show usage:

- Provider.
- Model.
- Input tokens.
- Output tokens.
- Cache read tokens.
- Cache write tokens.
- Estimated cost when pricing is configured.
- Budget status.

### Artifact Panel

Each run should show artifacts:

- Branch.
- Commit.
- Draft PR.
- Check runs.
- Changed files.
- Worktree path.
- Final issue comment.

## Policy Requirements

Policy gates should be enforced by the platform, not left only to prompt
discipline.

Initial policy gates:

- Deny direct mutation of a dirty managed checkout.
- Require isolated worktree per run.
- Require explicit repo binding before file edits.
- Require approval before pushing to protected branches.
- Require approval before touching secrets or credential files.
- Require approval before exceeding token or time budgets.
- Require validation evidence before marking a run complete.
- Require PR artifact before moving code-change tasks to review.

Long-term policy gates:

- Path-based ownership rules.
- Environment-specific approval rules.
- Dependency update rules.
- License and secret scanning rules.
- Production-change blackout windows.
- Per-agent permission profiles.

## Workflow Templates

Agent workflows should be reusable templates, similar to pipeline-as-code.

Candidate templates:

- `docs-change.yml`
- `bugfix.yml`
- `test-fix.yml`
- `dependency-update.yml`
- `repo-maintenance.yml`
- `investigation.yml`
- `review-response.yml`

Each template should define:

- Inputs.
- Required repo context.
- Allowed tools.
- Policy gates.
- Validation commands.
- Completion criteria.
- Required artifacts.
- Failure handling.

## Acceptance Criteria

This milestone is complete when a user can start a ticket from the Workbench and
answer these questions from the UI alone:

- What agent is working on this?
- Which runtime claimed it?
- What repo and branch is it using?
- What exact actions has it taken?
- What files did it change?
- What validation did it run?
- Did it open a PR?
- What did the PR contain?
- How many tokens did it use?
- Did it follow policy?
- Why did it fail, if it failed?
- What should the human reviewer do next?

Technical acceptance criteria:

- Agent run state is durable in the backend.
- Run events are persisted as an immutable ledger.
- Board cards link to run, issue, branch, PR, and usage records.
- The UI displays live run updates without requiring log or DB access.
- Token usage is visible per run.
- The managed repo path and GitHub repo are visible per run.
- Worktree creation and dirty-checkout avoidance are enforced centrally.
- Push and PR creation are recorded as artifacts.
- Smoke tests cover create ticket, start agent, run claimed, repo change,
  branch pushed, draft PR opened, usage recorded, and issue moved to review.

## Implementation Tracks

### Track 1: Run Ledger

- Add durable `agent_run` and `agent_run_event` records.
- Backfill current queue-task lifecycle into run events.
- Add event writers at queue, daemon, repo, GitHub, and usage boundaries.
- Expose `GET /api/workbench/runs/{id}`.

### Track 2: Workbench UI

- Add ticket detail drawer.
- Add live run timeline.
- Add artifact panel.
- Add token usage panel.
- Add failure and retry states.

### Track 3: Repo and GitHub Integration

- Treat GitHub as the external code artifact system.
- Move from local `gh` as the primary integration toward GitHub App
  installation and webhooks.
- Sync PR state, checks, comments, and review state back into Multica.

### Track 4: Policy and Approvals

- Add an internal policy decision boundary.
- Start with hardcoded policy checks.
- Move toward policy-as-code once the domain model is stable.
- Surface policy decisions in the run timeline.

### Track 5: Usage and Evaluation

- Display per-run token usage.
- Add per-agent and per-repo usage aggregation.
- Track success rate, PR acceptance rate, rework rate, elapsed time, and
  intervention rate.
- Add evaluation fixtures for common workflow templates.

## Recommended Next Milestone

Build the first production-shaped run detail experience:

> From a Workbench ticket, a user can start a Codex run and watch the durable
> run timeline progress from queued to PR opened, including repo, branch, PR,
> changed files, validation, final comment, and token usage.

This milestone should not expand authentication scope yet. Keep the current
local no-auth workbench boundary while making the run lifecycle durable and
observable.
