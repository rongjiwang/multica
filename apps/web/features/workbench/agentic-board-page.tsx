"use client";

import { AlertCircle, Archive, Bot, CheckCircle2, CircleDot, Clock, FolderGit2, GitBranch, GitPullRequest, HardDrive, Loader2, Plus, Trash2, User, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { cn } from "@multica/ui/lib/utils";

type WorkbenchAssignee = {
  type: "agent" | "human";
  name: string;
  initials: string;
  state: string;
};

type WorkbenchLifecycle = {
  stage_id: string;
  stage_label: string;
  state: string;
  status: string;
  detail?: string;
  time?: string;
  latest_message?: string;
  latest_message_time?: string;
  latest_message_age_seconds?: number;
  stale: boolean;
  current: boolean;
};

type WorkbenchTask = {
  id: string;
  key: string;
  title: string;
  project: string;
  priority: string;
  status: string;
  issue_id?: string;
  issue_key?: string;
  agent_task_id?: string;
  agent_task_status?: string;
  runtime_id?: string;
  runtime_name?: string;
  review_required: boolean;
  blocked_reason?: string;
  assignees: WorkbenchAssignee[];
  lifecycle?: WorkbenchLifecycle;
};

type WorkbenchColumn = {
  id: string;
  label: string;
  tasks: WorkbenchTask[];
};

type WorkbenchActivity = {
  id: string;
  agent: string;
  task_key: string;
  summary: string;
  state: string;
  time: string;
};

type WorkbenchApproval = {
  id: string;
  title: string;
  task_key: string;
  requested_by: string;
  reason: string;
};

type WorkbenchSnapshot = {
  workspace: {
    name: string;
    slug: string;
  };
  summary: {
    active_agents: number;
    wip_current: number;
    wip_limit: number;
    blocked: number;
    review_waiting: number;
  };
  columns: WorkbenchColumn[];
  activity: WorkbenchActivity[];
  approvals: WorkbenchApproval[];
};

type WorkbenchLocalRuntime = {
  available: boolean;
  id?: string;
  workspace_id?: string;
  daemon_id?: string;
  name?: string;
  provider: string;
  status: string;
  last_seen_at?: string;
};

type WorkbenchLocalRuntimeSnapshot = {
  codex: WorkbenchLocalRuntime;
};

type WorkbenchRepoHealthCheck = {
  id: string;
  label: string;
  status: "pass" | "warn" | "fail";
  detail: string;
};

type WorkbenchRepoHealthSnapshot = {
  summary: {
    ready: boolean;
    status: "ready" | "warning" | "blocked";
    passed: number;
    warnings: number;
    failed: number;
    total: number;
  };
  repo: {
    local_path: string;
    configured_remote_url?: string;
    remote_url?: string;
    github_repo?: string;
    branch?: string;
    head_sha?: string;
    dirty: boolean;
  };
  checks: WorkbenchRepoHealthCheck[];
};

type WorkbenchPreflightGate = {
  id: string;
  label: string;
  status: "pass" | "warn" | "block";
  detail: string;
};

type WorkbenchAgentPreflight = {
  ready: boolean;
  statusLabel: string;
  gates: WorkbenchPreflightGate[];
};

type WorkbenchDispatchResponse = {
  issue_id: string;
  issue_key: string;
  task_id: string;
  task_status: string;
  agent_id: string;
  agent_name: string;
  runtime_id: string;
  runtime_name: string;
};

type WorkbenchStartTaskResponse = {
  snapshot: WorkbenchSnapshot;
  dispatch: WorkbenchDispatchResponse;
};

type WorkbenchRunEvent = {
  id: string;
  label: string;
  state: string;
  status: string;
  time?: string;
  detail?: string;
  current?: boolean;
};

type WorkbenchRunArtifact = {
  type: string;
  label: string;
  value: string;
  url?: string;
};

type WorkbenchRunUsage = {
  provider: string;
  model: string;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
};

type WorkbenchRunPolicyGate = {
  id: string;
  label: string;
  status: string;
  detail: string;
  applied: boolean;
};

type WorkbenchRunLatestMessage = {
  type: string;
  content: string;
  time: string;
  age_seconds: number;
  stale: boolean;
};

type WorkbenchRunDetail = {
  run_id?: string;
  task: WorkbenchTask;
  issue: {
    id?: string;
    key?: string;
    title?: string;
    status?: string;
  };
  agent: {
    id?: string;
    name?: string;
    status?: string;
  };
  runtime: {
    id?: string;
    name?: string;
    status?: string;
  };
  timeline: WorkbenchRunEvent[];
  artifacts: WorkbenchRunArtifact[];
  usage: WorkbenchRunUsage[];
  usage_summary: {
    input_tokens: number;
    output_tokens: number;
    cache_read_tokens: number;
    cache_write_tokens: number;
    total_tokens: number;
  };
  policy_gates: WorkbenchRunPolicyGate[];
  latest_message?: WorkbenchRunLatestMessage;
  final_report?: string;
  failure_reason?: string;
};

const columnAccent: Record<string, string> = {
  ready: "border-t-sky-400",
  assigned: "border-t-slate-400",
  running: "border-t-emerald-400",
  review: "border-t-amber-400",
  done: "border-t-zinc-300",
};

const stateTone: Record<string, string> = {
  queued: "bg-sky-100 text-sky-800 ring-sky-200",
  running: "bg-emerald-100 text-emerald-800 ring-emerald-200",
  waiting: "bg-amber-100 text-amber-800 ring-amber-200",
  approval: "bg-amber-100 text-amber-800 ring-amber-200",
  reviewer: "bg-indigo-100 text-indigo-800 ring-indigo-200",
  done: "bg-zinc-100 text-zinc-700 ring-zinc-200",
  available: "bg-zinc-100 text-zinc-700 ring-zinc-200",
  idle: "bg-zinc-100 text-zinc-700 ring-zinc-200",
};

function normalizeWorkbenchSnapshot(snapshot: WorkbenchSnapshot): WorkbenchSnapshot {
  const columns = Array.isArray(snapshot.columns)
    ? snapshot.columns.map((column) => ({
        ...column,
        tasks: Array.isArray(column.tasks)
          ? column.tasks.map((task) => ({
              ...task,
              assignees: Array.isArray(task.assignees) ? task.assignees : [],
            }))
          : [],
      }))
    : [];
  return {
    ...snapshot,
    columns,
    activity: Array.isArray(snapshot.activity) ? snapshot.activity : [],
    approvals: Array.isArray(snapshot.approvals) ? snapshot.approvals : [],
  };
}

function normalizeWorkbenchRepoHealth(health: WorkbenchRepoHealthSnapshot): WorkbenchRepoHealthSnapshot {
  return {
    ...health,
    checks: Array.isArray(health.checks) ? health.checks : [],
  };
}

function normalizeWorkbenchRunDetail(detail: WorkbenchRunDetail): WorkbenchRunDetail {
  return {
    ...detail,
    timeline: Array.isArray(detail.timeline) ? detail.timeline : [],
    artifacts: Array.isArray(detail.artifacts) ? detail.artifacts : [],
    usage: Array.isArray(detail.usage) ? detail.usage : [],
    policy_gates: Array.isArray(detail.policy_gates) ? detail.policy_gates : [],
  };
}

function hasActiveWorkbenchCodexTask(snapshot: WorkbenchSnapshot | null): boolean {
  if (!snapshot) return false;
  const terminalStatuses = new Set(["completed", "failed", "error", "cancelled", "canceled"]);
  return snapshot.columns.some((column) =>
    column.tasks.some((task) => task.agent_task_id && !terminalStatuses.has(task.agent_task_status ?? "")),
  );
}

function countLocalDoneTasks(snapshot: WorkbenchSnapshot | null): number {
  const doneColumn = snapshot?.columns.find((column) => column.id === "done");
  if (!doneColumn) return 0;
  return doneColumn.tasks.filter((task) => !task.issue_id && !task.agent_task_id).length;
}

function countLocalSmokeTasks(snapshot: WorkbenchSnapshot | null): number {
  if (!snapshot) return 0;
  return snapshot.columns
    .flatMap((column) => column.tasks)
    .filter((task) => !task.issue_id && !task.agent_task_id && task.title.trim().toLowerCase().startsWith("smoke test ticket")).length;
}

function formatWorkbenchMessageAge(ageSeconds: number): string {
  if (ageSeconds < 60) return `${Math.max(0, Math.round(ageSeconds))}s`;
  const ageMinutes = Math.round(ageSeconds / 60);
  if (ageMinutes < 60) return `${ageMinutes}m`;
  const ageHours = Math.round(ageMinutes / 60);
  return `${ageHours}h`;
}

function buildAgentPreflight(
  runtime: WorkbenchLocalRuntime | null,
  repoHealth: WorkbenchRepoHealthSnapshot | null,
  allowDirtyCheckoutOverride = false,
): WorkbenchAgentPreflight {
  const runtimeReady = runtime?.available === true;
  const repoReady = repoHealth?.summary.ready === true;
  const repoBlocked = repoHealth?.summary.status === "blocked";
  const dirtyCheckout = repoHealth?.repo.dirty === true;
  const repoBinding = repoHealth?.checks.find((check) => check.id === "repo_binding");
  const worktree = repoHealth?.checks.find((check) => check.id === "git_worktree");

  const gates: WorkbenchPreflightGate[] = [
    {
      id: "runtime_availability",
      label: "Runtime availability",
      status: runtimeReady ? "pass" : "block",
      detail: runtimeReady ? `${runtime?.name ?? "Codex runtime"} is online` : `Codex runtime ${runtime?.status ?? "missing"}`,
    },
    {
      id: "repo_binding",
      label: "Explicit repo binding",
      status: repoBinding?.status === "fail" || repoBlocked ? "block" : repoBinding?.status === "warn" ? "warn" : "pass",
      detail: repoBinding?.detail ?? "Explicit managed repository binding will be attached to the work packet",
    },
    {
      id: "isolated_worktree",
      label: "Isolated worktree policy",
      status: worktree?.status === "fail" ? "block" : "pass",
      detail: "Each agent run must use a task-scoped worktree before file edits",
    },
    {
      id: "dirty_checkout_guard",
      label: "Dirty checkout guard",
      status: dirtyCheckout ? (allowDirtyCheckoutOverride ? "warn" : "block") : "pass",
      detail: dirtyCheckout
        ? allowDirtyCheckoutOverride
          ? "Dirty checkout override enabled; agent must use isolated worktree"
          : "Managed checkout is dirty; resolve changes or enable the dirty checkout override"
        : "Managed checkout has no local changes",
    },
    {
      id: "pr_validation_contract",
      label: "PR and validation contract",
      status: repoReady && !repoBlocked ? "pass" : "block",
      detail: "Code-change runs must return validation evidence and a draft PR before review",
    },
  ];
  const blockingGate = gates.find((gate) => gate.status === "block");
  const warningGate = gates.find((gate) => gate.status === "warn");
  return {
    ready: !blockingGate,
    statusLabel: blockingGate ? `Blocked: ${blockingGate.detail}` : warningGate ? "Ready with warnings" : "Ready for Codex dispatch",
    gates,
  };
}

function SummaryMetric({ label, value, tone }: { label: string; value: string; tone?: string }) {
  return (
    <div className="rounded-md border border-zinc-200 bg-white px-3 py-2 shadow-sm">
      <div className={cn("text-[18px] font-semibold leading-none text-zinc-950", tone)}>{value}</div>
      <div className="mt-1 text-[11px] font-medium uppercase tracking-[0.08em] text-zinc-500">{label}</div>
    </div>
  );
}

function AgentPreflightPanel({
  preflight,
  allowDirtyCheckoutOverride,
  onAllowDirtyCheckoutOverrideChange,
}: {
  preflight: WorkbenchAgentPreflight;
  allowDirtyCheckoutOverride: boolean;
  onAllowDirtyCheckoutOverrideChange: (next: boolean) => void;
}) {
  const dirtyGate = preflight.gates.find((gate) => gate.id === "dirty_checkout_guard");
  const showDirtyOverride = dirtyGate?.status === "block" || dirtyGate?.status === "warn";
  return (
    <section className="mt-3 rounded-md border border-zinc-300 bg-white px-3 py-2 shadow-sm">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-zinc-950">Agent orchestration preflight</h2>
          <p className="mt-0.5 text-xs text-zinc-500">{preflight.statusLabel}</p>
        </div>
        <span
          className={cn(
            "shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1",
            preflight.ready ? "bg-emerald-100 text-emerald-800 ring-emerald-200" : "bg-red-100 text-red-800 ring-red-200",
          )}
        >
          {preflight.ready ? "ready" : "blocked"}
        </span>
      </div>
      <div className="mt-2 grid gap-1.5 border-t border-zinc-100 pt-2">
        {preflight.gates.map((gate) => (
          <div key={gate.id} className="grid grid-cols-[18px_minmax(120px,0.7fr)_minmax(0,1.3fr)] items-center gap-2 text-[11px]">
            {gate.status === "pass" ? (
              <CheckCircle2 className="size-3.5 text-emerald-600" />
            ) : gate.status === "warn" ? (
              <AlertCircle className="size-3.5 text-amber-600" />
            ) : (
              <AlertCircle className="size-3.5 text-red-600" />
            )}
            <span className="font-semibold text-zinc-700">{gate.label}</span>
            <span className="truncate text-zinc-500">{gate.detail}</span>
          </div>
        ))}
      </div>
      <div className="mt-2 grid gap-1 border-t border-zinc-100 pt-2 text-[11px] text-zinc-500 sm:grid-cols-2">
        <div>
          <span className="font-semibold text-zinc-700">Agent initializer</span>
          <span className="ml-1">binds repo, budget, worktree policy, and final-report contract.</span>
        </div>
        <div>
          <span className="font-semibold text-zinc-700">Running agent</span>
          <span className="ml-1">executes assignment, records evidence, opens PR, and returns reviewer feedback.</span>
        </div>
      </div>
      {showDirtyOverride ? (
        <label className="mt-2 flex items-start gap-2 border-t border-zinc-100 pt-2 text-xs text-zinc-600">
          <input
            type="checkbox"
            checked={allowDirtyCheckoutOverride}
            onChange={(event) => onAllowDirtyCheckoutOverrideChange(event.currentTarget.checked)}
            className="mt-0.5 size-3.5 rounded border-zinc-300 text-zinc-950"
          />
          <span>
            <span className="font-semibold text-zinc-800">Allow dirty checkout override</span>
            <span className="ml-1">for this local session. Agent still must use an isolated worktree.</span>
          </span>
        </label>
      ) : null}
    </section>
  );
}

function LocalRuntimePanel({ runtime }: { runtime: WorkbenchLocalRuntime | null }) {
  const available = runtime?.available === true;
  return (
    <section className="mt-3 rounded-md border border-zinc-300 bg-white px-3 py-2 shadow-sm">
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2">
          <Bot className={cn("size-4 shrink-0", available ? "text-emerald-600" : "text-zinc-400")} />
          <div className="min-w-0">
            <h2 className="text-sm font-semibold text-zinc-950">Local Codex runtime</h2>
            <p className="truncate text-xs text-zinc-500">{runtime?.name ?? "No local Codex runtime registered"}</p>
          </div>
        </div>
        <span
          className={cn(
            "shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1",
            available ? "bg-emerald-100 text-emerald-800 ring-emerald-200" : "bg-zinc-100 text-zinc-600 ring-zinc-200",
          )}
        >
          {runtime?.status ?? "missing"}
        </span>
      </div>
      {runtime?.daemon_id ? (
        <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-zinc-100 pt-2 text-[11px] text-zinc-500">
          <span className="font-mono">{runtime.daemon_id}</span>
          {runtime.last_seen_at ? <span>last seen {runtime.last_seen_at}</span> : null}
        </div>
      ) : null}
    </section>
  );
}

function RepoIntegrationPanel({ health }: { health: WorkbenchRepoHealthSnapshot | null }) {
  const status = health?.summary.status ?? "blocked";
  const statusTone =
    status === "ready"
      ? "bg-emerald-100 text-emerald-800 ring-emerald-200"
      : status === "warning"
        ? "bg-amber-100 text-amber-800 ring-amber-200"
        : "bg-red-100 text-red-800 ring-red-200";

  return (
    <section className="mt-3 rounded-md border border-zinc-300 bg-white px-3 py-2 shadow-sm">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 items-start gap-2">
          <FolderGit2 className="mt-0.5 size-4 shrink-0 text-zinc-700" />
          <div className="min-w-0">
            <h2 className="text-sm font-semibold text-zinc-950">Managed project repo</h2>
            <p className="truncate text-xs text-zinc-500">
              {health?.repo.github_repo ?? health?.repo.remote_url ?? "Checking local checkout"}
            </p>
          </div>
        </div>
        <span className={cn("shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1", statusTone)}>
          {health ? status : "checking"}
        </span>
      </div>

      {health ? (
        <>
          <div className="mt-2 grid gap-1 border-t border-zinc-100 pt-2 text-[11px] text-zinc-500 sm:grid-cols-2">
            <span className="inline-flex min-w-0 items-center gap-1.5">
              <HardDrive className="size-3.5 shrink-0" />
              <span className="truncate font-mono">{health.repo.local_path}</span>
            </span>
            <span className="inline-flex min-w-0 items-center gap-1.5">
              <GitBranch className="size-3.5 shrink-0" />
              <span className="truncate font-mono">
                {health.repo.branch ?? "unknown"} {health.repo.head_sha ? `@ ${health.repo.head_sha}` : ""}
              </span>
            </span>
          </div>
          <div className="mt-2 grid gap-1.5">
            {health.checks.map((check) => (
              <div key={check.id} className="grid grid-cols-[18px_minmax(92px,0.8fr)_minmax(0,1.2fr)] items-center gap-2 text-[11px]">
                {check.status === "pass" ? (
                  <CheckCircle2 className="size-3.5 text-emerald-600" />
                ) : check.status === "warn" ? (
                  <AlertCircle className="size-3.5 text-amber-600" />
                ) : (
                  <AlertCircle className="size-3.5 text-red-600" />
                )}
                <span className="font-semibold text-zinc-700">{check.label}</span>
                <span className="truncate text-zinc-500">{check.detail}</span>
              </div>
            ))}
          </div>
        </>
      ) : (
        <div className="mt-2 flex items-center gap-2 border-t border-zinc-100 pt-2 text-xs text-zinc-500">
          <Loader2 className="size-3.5 animate-spin" />
          Checking repo health
        </div>
      )}
    </section>
  );
}

function AssigneePill({ assignee }: { assignee: WorkbenchAssignee }) {
  const isAgent = assignee.type === "agent";
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full px-2 py-1 text-[11px] font-medium ring-1",
        stateTone[assignee.state] ?? "bg-zinc-100 text-zinc-700 ring-zinc-200",
      )}
    >
      {isAgent ? <Bot className="size-3" /> : <User className="size-3" />}
      {assignee.name}
    </span>
  );
}

function TaskCard({
  task,
  onOpen,
  onArchive,
  onDragTask,
  pendingAction,
}: {
  task: WorkbenchTask;
  onOpen: (task: WorkbenchTask) => void;
  onArchive: (task: WorkbenchTask) => void;
  onDragTask: (taskID: string) => void;
  pendingAction: string | null;
}) {
  const hasRunningAgent = task.assignees.some((a) => a.type === "agent" && a.state === "running");
  const canArchive = Boolean(task.issue_id && task.agent_task_id && (task.status === "review" || task.status === "done"));
  const lifecycle = task.lifecycle;
  const lifecycleAge =
    typeof lifecycle?.latest_message_age_seconds === "number" ? formatWorkbenchMessageAge(lifecycle.latest_message_age_seconds) : null;
  return (
    <article
      aria-label={`Task ${task.key}`}
      draggable
      onPointerDown={(event) => {
        if ((event.target as HTMLElement).closest("button")) return;
        if (event.button === 0) onDragTask(task.id);
      }}
      onMouseDown={(event) => {
        if ((event.target as HTMLElement).closest("button")) return;
        if (event.button === 0) onDragTask(task.id);
      }}
      onDragStart={(event) => {
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", task.id);
        onDragTask(task.id);
      }}
      className="group rounded-md border border-zinc-200 bg-white p-3 shadow-sm transition hover:-translate-y-0.5 hover:border-zinc-300 hover:shadow-md"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="font-mono text-[11px] font-semibold text-zinc-500">{task.key}</span>
            <span className="rounded bg-zinc-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-zinc-600">
              {task.priority}
            </span>
            {task.review_required ? (
              <span className="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-amber-800">
                review
              </span>
            ) : null}
          </div>
          <h3 className="mt-2 text-sm font-semibold leading-snug text-zinc-950">{task.title}</h3>
        </div>
        {hasRunningAgent ? (
          <span className="relative mt-1 flex size-2.5 shrink-0">
            <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-60" />
            <span className="relative inline-flex size-2.5 rounded-full bg-emerald-500" />
          </span>
        ) : null}
      </div>

      <div className="mt-3 space-y-2 border-t border-zinc-100 pt-3">
        <span className="block text-xs font-medium text-zinc-500">{task.project}</span>
        {task.agent_task_id ? (
          <div className="rounded border border-emerald-200 bg-emerald-50 px-2 py-1 text-[11px] font-medium text-emerald-900">
            <span className="font-mono">{task.agent_task_id}</span>
            {task.agent_task_status ? <span className="ml-1 text-emerald-700">({task.agent_task_status})</span> : null}
          </div>
        ) : null}
        {lifecycle ? (
          <section
            className={cn(
              "rounded-md border px-2 py-2 text-xs",
              lifecycle.stale ? "border-amber-200 bg-amber-50" : "border-zinc-200 bg-zinc-50",
            )}
          >
            <div className="flex items-center justify-between gap-2">
              <span className="min-w-0 truncate font-semibold text-zinc-950">{lifecycle.stage_label}</span>
              <span className={cn("shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold ring-1", stateTone[lifecycle.state] ?? stateTone.idle)}>
                {lifecycle.status}
              </span>
            </div>
            {lifecycle.detail ? <p className="mt-1 line-clamp-2 leading-4 text-zinc-600">{lifecycle.detail}</p> : null}
            {lifecycle.latest_message ? (
              <p className="mt-1 line-clamp-2 border-t border-zinc-200 pt-1 leading-4 text-zinc-700">{lifecycle.latest_message}</p>
            ) : null}
            {lifecycle.stale && lifecycleAge ? (
              <p className="mt-1 inline-flex items-center gap-1 font-semibold text-amber-800">
                <Clock className="size-3" />
                No update for {lifecycleAge}
              </p>
            ) : null}
          </section>
        ) : null}
        <div className="flex flex-wrap gap-1.5">
          {task.assignees.map((assignee) => (
            <AssigneePill key={`${task.id}-${assignee.type}-${assignee.name}`} assignee={assignee} />
          ))}
        </div>
        <div className="mt-1 flex flex-wrap items-center gap-2">
          <button
            type="button"
            aria-label={`Open ${task.key} details`}
            onClick={() => onOpen(task)}
            className="text-xs font-semibold text-zinc-700 underline-offset-4 hover:text-zinc-950 hover:underline focus:outline-none focus:ring-2 focus:ring-zinc-950"
          >
            Details
          </button>
          {canArchive ? (
            <button
              type="button"
              aria-label={`Archive ${task.key}`}
              title="Archive this durable ticket from the active board"
              onClick={() => onArchive(task)}
              disabled={pendingAction === `archive:${task.id}`}
              className="inline-flex items-center gap-1 rounded-md border border-zinc-200 px-1.5 py-1 text-xs font-semibold text-zinc-600 hover:border-zinc-300 hover:bg-zinc-50 hover:text-zinc-950 disabled:cursor-not-allowed disabled:text-zinc-400"
            >
              {pendingAction === `archive:${task.id}` ? <Loader2 className="size-3 animate-spin" /> : <Archive className="size-3" />}
              Archive
            </button>
          ) : null}
        </div>
      </div>
    </article>
  );
}

function WorkbenchColumnView({
  column,
  draggingTaskID,
  onDragTask,
  onDropTask,
  onOpenTask,
  onArchiveTask,
  pendingAction,
}: {
  column: WorkbenchColumn;
  draggingTaskID: string | null;
  onDragTask: (taskID: string) => void;
  onDropTask: (taskID: string, columnID: string) => void;
  onOpenTask: (task: WorkbenchTask) => void;
  onArchiveTask: (task: WorkbenchTask) => void;
  pendingAction: string | null;
}) {
  return (
    <section
      role="region"
      aria-label={`${column.label} column`}
      onDragOver={(event) => {
        event.preventDefault();
        event.dataTransfer.dropEffect = "move";
      }}
      onPointerUp={() => {
        if (draggingTaskID) onDropTask(draggingTaskID, column.id);
      }}
      onMouseUp={() => {
        if (draggingTaskID) onDropTask(draggingTaskID, column.id);
      }}
      onDrop={(event) => {
        event.preventDefault();
        const taskID = event.dataTransfer.getData("text/plain") || draggingTaskID;
        if (taskID) onDropTask(taskID, column.id);
      }}
      className={cn(
        "min-w-0 rounded-md border border-t-4 border-zinc-200 bg-zinc-50/80 transition",
        draggingTaskID ? "outline outline-1 outline-dashed outline-zinc-300" : "",
        columnAccent[column.id] ?? "border-t-zinc-300",
      )}
    >
      <header className="flex items-center justify-between border-b border-zinc-200 px-3 py-2">
        <div className="flex items-center gap-2">
          <CircleDot className="size-3.5 text-zinc-500" />
          <h2 className="text-sm font-semibold text-zinc-900">{column.label}</h2>
        </div>
        <span className="rounded-full bg-white px-2 py-0.5 text-xs font-semibold text-zinc-500 ring-1 ring-zinc-200">
          {column.tasks.length}
        </span>
      </header>
      <div className="space-y-2 p-2">
        {column.tasks.map((task) => (
          <TaskCard key={task.id} task={task} onOpen={onOpenTask} onArchive={onArchiveTask} onDragTask={onDragTask} pendingAction={pendingAction} />
        ))}
      </div>
    </section>
  );
}

function ActivityRail({
  activity,
  approvals,
  tasks,
  pendingAction,
  onApprovalAction,
}: {
  activity: WorkbenchActivity[];
  approvals: WorkbenchApproval[];
  tasks: WorkbenchTask[];
  pendingAction: string | null;
  onApprovalAction: (approval: WorkbenchApproval, action: "approve" | "request-changes") => void;
}) {
  const lifecycleTasks = tasks.filter((task) => task.lifecycle).slice(0, 8);

  return (
    <aside className="flex min-h-0 flex-col border-l border-zinc-200 bg-white">
      <div className="border-b border-zinc-200 px-4 py-4">
        <div className="flex items-center gap-2">
          <Loader2 className="size-4 text-emerald-600" />
          <h2 className="text-sm font-semibold text-zinc-950">Live agent work</h2>
        </div>
        <p className="mt-1 text-xs leading-5 text-zinc-500">Progress and intervention points stay visible while the board remains primary.</p>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
        {lifecycleTasks.length > 0 ? (
          <div className="mb-5">
            <div className="mb-2 flex items-center gap-2">
              <CircleDot className="size-4 text-emerald-600" />
              <h2 className="text-sm font-semibold text-zinc-950">Lifecycle feed</h2>
            </div>
            <div className="space-y-3">
              {lifecycleTasks.map((task) => {
                const lifecycle = task.lifecycle;
                if (!lifecycle) return null;
                const lifecycleAge =
                  typeof lifecycle.latest_message_age_seconds === "number" ? formatWorkbenchMessageAge(lifecycle.latest_message_age_seconds) : null;
                return (
                  <div key={`${task.id}-${lifecycle.stage_id}`} className={cn("rounded-md border p-3", lifecycle.stale ? "border-amber-200 bg-amber-50" : "border-zinc-200 bg-zinc-50")}>
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono text-[11px] font-semibold text-zinc-500">{task.key}</span>
                      <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1", stateTone[lifecycle.state] ?? stateTone.idle)}>
                        {lifecycle.status}
                      </span>
                    </div>
                    <div className="mt-2 text-sm font-semibold text-zinc-950">{lifecycle.stage_label}</div>
                    {lifecycle.detail ? <p className="mt-1 line-clamp-2 text-xs leading-5 text-zinc-600">{lifecycle.detail}</p> : null}
                    {lifecycle.latest_message ? <p className="mt-1 line-clamp-2 text-xs leading-5 text-zinc-700">{lifecycle.latest_message}</p> : null}
                    {lifecycle.stale && lifecycleAge ? <p className="mt-1 text-[11px] font-semibold text-amber-800">No update for {lifecycleAge}</p> : null}
                  </div>
                );
              })}
            </div>
          </div>
        ) : null}

        <div className="space-y-3">
          {activity.map((item, index) => (
            <div key={`${item.id}-${index}`} className="rounded-md border border-zinc-200 bg-zinc-50 p-3">
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-zinc-900">
                  <Bot className="size-3.5 text-emerald-600" />
                  {item.agent}
                </span>
                <span className="text-[11px] text-zinc-500">{item.time}</span>
              </div>
              <p className="mt-2 text-sm leading-5 text-zinc-700">{item.summary}</p>
              <div className="mt-2 flex items-center justify-between">
                <span className="font-mono text-[11px] font-semibold text-zinc-500">{item.task_key}</span>
                <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1", stateTone[item.state] ?? stateTone.idle)}>
                  {item.state}
                </span>
              </div>
            </div>
          ))}
        </div>

        <div className="mt-5">
          <div className="mb-2 flex items-center gap-2">
            <AlertCircle className="size-4 text-amber-600" />
            <h2 className="text-sm font-semibold text-zinc-950">Human gates</h2>
          </div>
          <div className="space-y-3">
            {approvals.map((approval) => (
              <div key={approval.id} className="rounded-md border border-amber-200 bg-amber-50 p-3">
                <div className="flex items-center gap-2">
                  <GitPullRequest className="size-3.5 text-amber-700" />
                  <span className="font-mono text-[11px] font-semibold text-amber-800">{approval.task_key}</span>
                </div>
                <h3 className="mt-2 text-sm font-semibold leading-5 text-zinc-950">{approval.title}</h3>
                <p className="mt-1 text-xs leading-5 text-zinc-600">{approval.reason}</p>
                <div className="mt-3 text-[11px] font-semibold uppercase tracking-[0.08em] text-amber-800">
                  requested by {approval.requested_by}
                </div>
                <div className="mt-3 grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    aria-label={`Approve ${approval.task_key}`}
                    disabled={pendingAction !== null}
                    onClick={() => onApprovalAction(approval, "approve")}
                    className="rounded-md bg-zinc-950 px-2.5 py-2 text-xs font-semibold text-white transition hover:bg-zinc-800 disabled:cursor-not-allowed disabled:opacity-60"
                  >
                    {pendingAction === `${approval.id}:approve` ? "Approving" : "Approve"}
                  </button>
                  <button
                    type="button"
                    disabled={pendingAction !== null}
                    onClick={() => onApprovalAction(approval, "request-changes")}
                    className="rounded-md border border-amber-300 bg-white px-2.5 py-2 text-xs font-semibold text-amber-900 transition hover:bg-amber-100 disabled:cursor-not-allowed disabled:opacity-60"
                  >
                    {pendingAction === `${approval.id}:request-changes` ? "Sending" : "Request changes"}
                  </button>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </aside>
  );
}

function LoadingState() {
  return (
    <main className="min-h-screen bg-[#f4f2ed] text-zinc-700">
      <div className="grid min-h-screen grid-cols-[72px_minmax(0,1fr)_340px]">
        <div className="border-r border-zinc-300 bg-zinc-950" />
        <section className="min-w-0">
          <header className="border-b border-zinc-300 bg-[#fbfaf7] px-6 py-5">
            <div className="flex items-center gap-3 text-sm font-semibold text-zinc-700">
              <Loader2 className="size-4 animate-spin" />
              Loading workbench board
            </div>
            <div className="mt-5 grid grid-cols-4 gap-2">
              {[0, 1, 2, 3].map((item) => (
                <div key={item} className="h-14 rounded-md border border-zinc-200 bg-white/80" />
              ))}
            </div>
          </header>
          <div className="grid h-[calc(100vh-132px)] min-w-[980px] grid-cols-5 gap-3 p-4">
            {[0, 1, 2, 3, 4].map((item) => (
              <div key={item} data-testid="workbench-skeleton-column" className="rounded-md border border-zinc-200 bg-zinc-50 p-3">
                <div className="h-4 w-24 rounded bg-zinc-200" />
                <div className="mt-5 space-y-3">
                  <div className="h-28 rounded-md border border-zinc-200 bg-white" />
                  <div className="h-20 rounded-md border border-zinc-200 bg-white" />
                </div>
              </div>
            ))}
          </div>
        </section>
        <aside className="border-l border-zinc-200 bg-white p-4">
          <div className="h-4 w-36 rounded bg-zinc-200" />
          <div className="mt-5 space-y-3">
            <div className="h-24 rounded-md border border-zinc-200 bg-zinc-50" />
            <div className="h-24 rounded-md border border-zinc-200 bg-zinc-50" />
          </div>
        </aside>
      </div>
    </main>
  );
}

function ErrorState({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <main className="flex min-h-screen items-center justify-center bg-zinc-100 text-zinc-700">
      <div className="max-w-md rounded-md border border-red-200 bg-white px-4 py-3 shadow-sm">
        <h1 className="flex items-center gap-2 font-semibold text-red-700">
          <AlertCircle className="size-4" />
          Workbench unavailable
        </h1>
        <p className="mt-2 text-sm text-zinc-600">{message}</p>
        <button
          type="button"
          onClick={onRetry}
          className="mt-4 rounded-md bg-zinc-950 px-3 py-2 text-sm font-semibold text-white transition hover:bg-zinc-800"
        >
          Retry loading workbench
        </button>
      </div>
    </main>
  );
}

function TokenCount({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-md border border-zinc-200 bg-zinc-50 px-2 py-1.5">
      <div className="font-mono text-sm font-semibold text-zinc-950">{value.toLocaleString()}</div>
      <div className="mt-0.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-zinc-500">{label}</div>
    </div>
  );
}

function TaskDetailDrawer({
  task,
  runDetail,
  runDetailPending,
  onClose,
}: {
  task: WorkbenchTask;
  runDetail: WorkbenchRunDetail | null;
  runDetailPending: boolean;
  onClose: () => void;
}) {
  const lifecycle = runDetail?.task.lifecycle ?? task.lifecycle;
  const lifecycleAge =
    typeof lifecycle?.latest_message_age_seconds === "number" ? formatWorkbenchMessageAge(lifecycle.latest_message_age_seconds) : null;
  const initializerEvents = runDetail?.timeline.filter((event) => event.id === "initializing" || event.id === "initialized") ?? [];
  const initializerPolicy = runDetail?.policy_gates.find((gate) => gate.id === "initializer_ready");

  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-zinc-950/20" onClick={onClose}>
      <aside
        role="dialog"
        aria-modal="true"
        aria-label={`${task.key} details`}
        className="h-full w-full max-w-md border-l border-zinc-200 bg-white shadow-2xl"
        onClick={(event) => event.stopPropagation()}
      >
        <header className="flex items-start justify-between gap-4 border-b border-zinc-200 px-5 py-4">
          <div>
            <div className="font-mono text-xs font-semibold text-zinc-500">{task.key}</div>
            <h2 className="mt-1 text-lg font-semibold leading-6 text-zinc-950">{task.title}</h2>
          </div>
          <button
            type="button"
            aria-label="Close task details"
            onClick={onClose}
            className="flex size-8 items-center justify-center rounded-md text-zinc-500 hover:bg-zinc-100 hover:text-zinc-950"
          >
            <X className="size-4" />
          </button>
        </header>
        <div className="h-[calc(100%-73px)] space-y-5 overflow-y-auto px-5 py-5">
          <section>
            <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Current state</h3>
            <div className="mt-2 inline-flex rounded-full bg-zinc-100 px-2.5 py-1 text-sm font-semibold text-zinc-800 ring-1 ring-zinc-200">
              {task.status}
            </div>
          </section>
          {lifecycle ? (
            <section className={cn("rounded-md border p-3", lifecycle.stale ? "border-amber-200 bg-amber-50" : "border-zinc-200 bg-zinc-50")}>
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <h3 className={cn("text-xs font-semibold uppercase tracking-[0.08em]", lifecycle.stale ? "text-amber-800" : "text-zinc-500")}>
                    Current lifecycle
                  </h3>
                  <div className="mt-2 text-sm font-semibold text-zinc-950">{lifecycle.stage_label}</div>
                </div>
                <span className={cn("shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold ring-1", stateTone[lifecycle.state] ?? stateTone.idle)}>
                  {lifecycle.status}
                </span>
              </div>
              {lifecycle.detail ? <p className="mt-2 text-sm leading-5 text-zinc-700">{lifecycle.detail}</p> : null}
              {lifecycle.latest_message ? <p className="mt-2 whitespace-pre-wrap text-sm leading-5 text-zinc-700">{lifecycle.latest_message}</p> : null}
              {lifecycle.stale && lifecycleAge ? <p className="mt-2 text-xs font-semibold text-amber-800">No update for {lifecycleAge}</p> : null}
            </section>
          ) : null}
          {task.agent_task_id ? (
            <section className="rounded-md border border-emerald-200 bg-emerald-50 p-3">
              <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-emerald-800">Codex task</h3>
              <div className="mt-2 space-y-1 text-sm text-zinc-800">
                <div>
                  <span className="text-zinc-500">Queue id </span>
                  <span className="font-mono">{task.agent_task_id}</span>
                </div>
                {task.issue_key ? (
                  <div>
                    <span className="text-zinc-500">Issue </span>
                    <span className="font-mono">{task.issue_key}</span>
                  </div>
                ) : null}
                {task.runtime_name ? <div>{task.runtime_name}</div> : null}
                {runDetail?.run_id ? (
                  <div>
                    <span className="text-zinc-500">Run </span>
                    <a
                      className="font-mono text-zinc-950 underline-offset-4 hover:underline"
                      href={`/api/workbench/runs/${runDetail.run_id}`}
                    >
                      {runDetail.run_id}
                    </a>
                  </div>
                ) : null}
              </div>
            </section>
          ) : null}
          {runDetailPending ? (
            <section className="flex items-center gap-2 rounded-md border border-zinc-200 bg-zinc-50 p-3 text-sm text-zinc-600">
              <Loader2 className="size-4 animate-spin" />
              Loading run evidence
            </section>
          ) : null}
          {runDetail ? (
            <>
              {initializerEvents.length > 0 || initializerPolicy ? (
                <section className="rounded-md border border-zinc-200 bg-zinc-50 p-3">
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Run initializer</h3>
                      <p className="mt-1 text-sm leading-5 text-zinc-700">Prepared the repo contract before the coding agent began work.</p>
                    </div>
                    {initializerPolicy ? (
                      <span
                        className={cn(
                          "shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold ring-1",
                          initializerPolicy.status === "pass"
                            ? "bg-emerald-100 text-emerald-800 ring-emerald-200"
                            : "bg-amber-100 text-amber-800 ring-amber-200",
                        )}
                      >
                        {initializerPolicy.status}
                      </span>
                    ) : null}
                  </div>
                  <div className="mt-3 space-y-2">
                    {initializerEvents.map((event) => (
                      <div key={event.id} className="rounded-md border border-zinc-200 bg-white px-2 py-2">
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-sm font-semibold text-zinc-950">{event.label}</span>
                          <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-semibold ring-1", stateTone[event.state] ?? stateTone.idle)}>
                            {event.status}
                          </span>
                        </div>
                        {event.detail ? <p className="mt-1 text-xs leading-5 text-zinc-600">{event.detail}</p> : null}
                      </div>
                    ))}
                    {initializerPolicy ? (
                      <div className="rounded-md border border-zinc-200 bg-white px-2 py-2">
                        <div className="text-sm font-semibold text-zinc-950">{initializerPolicy.label}</div>
                        <p className="mt-1 text-xs leading-5 text-zinc-600">{initializerPolicy.detail}</p>
                      </div>
                    ) : null}
                  </div>
                </section>
              ) : null}

              {runDetail.latest_message ? (
                <section className={cn("rounded-md border p-3", runDetail.latest_message.stale ? "border-amber-200 bg-amber-50" : "border-zinc-200 bg-zinc-50")}>
                  <div className="flex items-start justify-between gap-3">
                    <h3 className={cn("text-xs font-semibold uppercase tracking-[0.08em]", runDetail.latest_message.stale ? "text-amber-800" : "text-zinc-500")}>
                      Latest agent message
                    </h3>
                    <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-semibold ring-1", runDetail.latest_message.stale ? "bg-amber-100 text-amber-800 ring-amber-200" : "bg-zinc-100 text-zinc-600 ring-zinc-200")}>
                      {runDetail.latest_message.stale ? `No update for ${formatWorkbenchMessageAge(runDetail.latest_message.age_seconds)}` : formatWorkbenchMessageAge(runDetail.latest_message.age_seconds)}
                    </span>
                  </div>
                  <p className="mt-2 whitespace-pre-wrap text-sm leading-5 text-zinc-700">{runDetail.latest_message.content}</p>
                  {runDetail.latest_message.time ? <p className="mt-2 font-mono text-[10px] text-zinc-500">{runDetail.latest_message.time}</p> : null}
                </section>
              ) : null}

              <section className="rounded-md border border-zinc-200 p-3">
                <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Run timeline</h3>
                <div className="mt-3 space-y-2">
                  {runDetail.timeline.map((event) => (
                    <div key={event.id} className="grid grid-cols-[18px_minmax(0,1fr)] gap-2">
                      {event.status === "complete" ? (
                        <CheckCircle2 className="mt-0.5 size-4 text-emerald-600" />
                      ) : event.status === "failed" ? (
                        <AlertCircle className="mt-0.5 size-4 text-red-600" />
                      ) : (
                        <CircleDot className={cn("mt-0.5 size-4", event.current ? "text-amber-600" : "text-zinc-300")} />
                      )}
                      <div className="min-w-0">
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-sm font-semibold text-zinc-950">{event.label}</span>
                          <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-semibold ring-1", stateTone[event.state] ?? stateTone.idle)}>
                            {event.status}
                          </span>
                        </div>
                        {event.detail ? <p className="mt-0.5 truncate text-xs text-zinc-500">{event.detail}</p> : null}
                        {event.time ? <p className="mt-0.5 font-mono text-[10px] text-zinc-400">{event.time}</p> : null}
                      </div>
                    </div>
                  ))}
                </div>
              </section>

              <section className="rounded-md border border-zinc-200 p-3">
                <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Artifacts</h3>
                {runDetail.artifacts.length > 0 ? (
                  <div className="mt-3 space-y-2">
                    {runDetail.artifacts.map((artifact) => (
                      <div key={`${artifact.type}-${artifact.value}`} className="min-w-0 rounded-md bg-zinc-50 px-2 py-2">
                        <div className="text-[11px] font-semibold uppercase tracking-[0.08em] text-zinc-500">{artifact.label}</div>
                        {artifact.url ? (
                          <a className="mt-1 block truncate font-mono text-xs font-semibold text-zinc-950 underline-offset-4 hover:underline" href={artifact.url}>
                            {artifact.value}
                          </a>
                        ) : (
                          <div className="mt-1 truncate font-mono text-xs font-semibold text-zinc-950">{artifact.value}</div>
                        )}
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="mt-2 text-sm text-zinc-500">No artifacts recorded yet.</p>
                )}
              </section>

              <section className="rounded-md border border-zinc-200 p-3">
                <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Token usage</h3>
                <div className="mt-3 grid grid-cols-2 gap-2">
                  <TokenCount label="Input" value={runDetail.usage_summary.input_tokens} />
                  <TokenCount label="Output" value={runDetail.usage_summary.output_tokens} />
                  <TokenCount label="Cache read" value={runDetail.usage_summary.cache_read_tokens} />
                  <TokenCount label="Cache write" value={runDetail.usage_summary.cache_write_tokens} />
                </div>
                {runDetail.usage.length > 0 ? (
                  <div className="mt-3 space-y-1 text-xs text-zinc-600">
                    {runDetail.usage.map((usage) => (
                      <div key={`${usage.provider}-${usage.model}`} className="flex items-center justify-between gap-2">
                        <span>{usage.provider}</span>
                        <span className="font-mono">{usage.model}</span>
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="mt-2 text-sm text-zinc-500">No token usage recorded yet.</p>
                )}
              </section>

              <section className="rounded-md border border-zinc-200 p-3">
                <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Policy gates</h3>
                <div className="mt-3 space-y-2">
                  {runDetail.policy_gates.map((gate) => (
                    <div key={gate.id} className="grid grid-cols-[18px_minmax(0,1fr)] gap-2 text-sm">
                      {gate.status === "warn" ? (
                        <AlertCircle className="mt-0.5 size-4 text-amber-600" />
                      ) : gate.applied ? (
                        <CheckCircle2 className="mt-0.5 size-4 text-emerald-600" />
                      ) : (
                        <Clock className="mt-0.5 size-4 text-zinc-400" />
                      )}
                      <div className="min-w-0">
                        <div className="font-semibold text-zinc-950">{gate.label}</div>
                        <p className="truncate text-xs text-zinc-500">{gate.detail}</p>
                      </div>
                    </div>
                  ))}
                </div>
              </section>

              {runDetail.final_report ? (
                <section className="rounded-md border border-zinc-200 bg-zinc-50 p-3">
                  <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Final report</h3>
                  <p className="mt-2 whitespace-pre-wrap text-sm leading-5 text-zinc-700">{runDetail.final_report}</p>
                </section>
              ) : null}
            </>
          ) : task.agent_task_id && !runDetailPending ? (
            <section className="rounded-md border border-zinc-200 bg-zinc-50 p-3 text-sm text-zinc-500">Run evidence is not available yet.</section>
          ) : null}
          <section className="grid grid-cols-2 gap-3">
            <div className="rounded-md border border-zinc-200 p-3">
              <div className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Project</div>
              <div className="mt-1 text-sm font-semibold text-zinc-950">{task.project}</div>
            </div>
            <div className="rounded-md border border-zinc-200 p-3">
              <div className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Priority</div>
              <div className="mt-1 text-sm font-semibold text-zinc-950">{task.priority}</div>
            </div>
          </section>
          <section>
            <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-zinc-500">Assignees</h3>
            <div className="mt-2 flex flex-wrap gap-2">
              {task.assignees.map((assignee) => (
                <AssigneePill key={`${task.id}-drawer-${assignee.type}-${assignee.name}`} assignee={assignee} />
              ))}
            </div>
          </section>
          {task.review_required ? (
            <section className="rounded-md border border-amber-200 bg-amber-50 p-3">
              <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-amber-800">Review required</h3>
              <p className="mt-1 text-sm leading-5 text-zinc-700">This task is waiting on a human gate before the agent workflow continues.</p>
            </section>
          ) : null}
          {task.blocked_reason ? (
            <section className="rounded-md border border-red-200 bg-red-50 p-3">
              <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-red-800">Blocked reason</h3>
              <p className="mt-1 text-sm leading-5 text-zinc-700">{task.blocked_reason}</p>
            </section>
          ) : null}
        </div>
      </aside>
    </div>
  );
}

function NewTicketDialog({
  onClose,
  onCreate,
}: {
  onClose: () => void;
  onCreate: (input: { title: string; assignee: string; project: string; priority: string }) => void | Promise<void>;
}) {
  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-zinc-950/25 px-4" onClick={onClose}>
      <form
        role="dialog"
        aria-modal="true"
        aria-label="New ticket"
        className="w-full max-w-lg rounded-md border border-zinc-200 bg-white shadow-2xl"
        onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          onCreate({
            title: String(form.get("title") ?? "").trim(),
            assignee: String(form.get("assignee") ?? "Codex"),
            project: String(form.get("project") ?? "Workbench").trim() || "Workbench",
            priority: String(form.get("priority") ?? "Medium"),
          });
        }}
      >
        <header className="flex items-start justify-between gap-4 border-b border-zinc-200 px-5 py-4">
          <div>
            <h2 className="text-lg font-semibold text-zinc-950">New ticket</h2>
            <p className="mt-1 text-sm leading-5 text-zinc-500">Create a demo task and assign it to a human or agent.</p>
          </div>
          <button
            type="button"
            aria-label="Close new ticket"
            onClick={onClose}
            className="flex size-8 items-center justify-center rounded-md text-zinc-500 hover:bg-zinc-100 hover:text-zinc-950"
          >
            <X className="size-4" />
          </button>
        </header>
        <div className="space-y-4 px-5 py-5">
          <label className="block text-sm font-semibold text-zinc-900">
            Title
            <input
              name="title"
              required
              className="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm font-normal text-zinc-950 outline-none focus:border-zinc-950 focus:ring-1 focus:ring-zinc-950"
              placeholder="Describe the task"
            />
          </label>
          <div className="grid grid-cols-3 gap-3">
            <label className="block text-sm font-semibold text-zinc-900">
              Project
              <input
                name="project"
                defaultValue="Workbench"
                className="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm font-normal text-zinc-950 outline-none focus:border-zinc-950 focus:ring-1 focus:ring-zinc-950"
              />
            </label>
            <label className="block text-sm font-semibold text-zinc-900">
              Priority
              <select
                name="priority"
                defaultValue="Medium"
                className="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm font-normal text-zinc-950 outline-none focus:border-zinc-950 focus:ring-1 focus:ring-zinc-950"
              >
                <option>Low</option>
                <option>Medium</option>
                <option>High</option>
                <option>Urgent</option>
              </select>
            </label>
            <label className="block text-sm font-semibold text-zinc-900">
              Assignee
              <select
                name="assignee"
                defaultValue="Codex"
                className="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm font-normal text-zinc-950 outline-none focus:border-zinc-950 focus:ring-1 focus:ring-zinc-950"
              >
                <option>Codex</option>
                <option>Claude</option>
                <option>Kiro</option>
                <option>Gemini</option>
                <option>You</option>
              </select>
            </label>
          </div>
        </div>
        <footer className="flex justify-end gap-2 border-t border-zinc-200 px-5 py-4">
          <button type="button" onClick={onClose} className="rounded-md border border-zinc-300 px-3 py-2 text-sm font-semibold text-zinc-700 hover:bg-zinc-50">
            Cancel
          </button>
          <button type="submit" className="rounded-md bg-zinc-950 px-3 py-2 text-sm font-semibold text-white hover:bg-zinc-800">
            Create ticket
          </button>
        </footer>
      </form>
    </div>
  );
}

export function AgenticBoardPage() {
  const [snapshot, setSnapshot] = useState<WorkbenchSnapshot | null>(null);
  const [localRuntime, setLocalRuntime] = useState<WorkbenchLocalRuntime | null>(null);
  const [repoHealth, setRepoHealth] = useState<WorkbenchRepoHealthSnapshot | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [actionNotice, setActionNotice] = useState<string | null>(null);
  const [draggingTaskID, setDraggingTaskID] = useState<string | null>(null);
  const [isCreatingTicket, setIsCreatingTicket] = useState(false);
  const [selectedTask, setSelectedTask] = useState<WorkbenchTask | null>(null);
  const [selectedRunDetail, setSelectedRunDetail] = useState<WorkbenchRunDetail | null>(null);
  const [selectedRunDetailPending, setSelectedRunDetailPending] = useState(false);
  const [pendingAction, setPendingAction] = useState<string | null>(null);
  const [allowDirtyCheckoutOverride, setAllowDirtyCheckoutOverride] = useState(false);

  const agentPreflight = useMemo(
    () => buildAgentPreflight(localRuntime, repoHealth, allowDirtyCheckoutOverride),
    [allowDirtyCheckoutOverride, localRuntime, repoHealth],
  );
  const localDoneTaskCount = useMemo(() => countLocalDoneTasks(snapshot), [snapshot]);
  const localSmokeTaskCount = useMemo(() => countLocalSmokeTasks(snapshot), [snapshot]);

  const loadSnapshot = useCallback(() => {
    setError(null);
    let active = true;
    fetch("/api/demo/agent-board", { cache: "no-store" })
      .then(async (res) => {
        if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
        return (await res.json()) as WorkbenchSnapshot;
      })
      .then((data) => {
        if (active) setSnapshot(normalizeWorkbenchSnapshot(data));
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : "Unknown error");
      });
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => loadSnapshot(), [loadSnapshot]);

  useEffect(() => {
    if (!hasActiveWorkbenchCodexTask(snapshot)) return;
    const interval = window.setInterval(() => {
      fetch("/api/demo/agent-board", { cache: "no-store" })
        .then(async (res) => {
          if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
          return (await res.json()) as WorkbenchSnapshot;
        })
        .then((data) => {
          const nextSnapshot = normalizeWorkbenchSnapshot(data);
          setSnapshot(nextSnapshot);
          setSelectedTask((current) => {
            if (!current) return current;
            return nextSnapshot.columns.flatMap((column) => column.tasks).find((task) => task.id === current.id) ?? current;
          });
        })
        .catch((err) => setError(err instanceof Error ? err.message : "Unknown error"));
    }, 5_000);
    return () => window.clearInterval(interval);
  }, [snapshot]);

  useEffect(() => {
    let active = true;
    fetch("/api/demo/agent-board/local-runtime", { cache: "no-store" })
      .then(async (res) => {
        if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
        return (await res.json()) as WorkbenchLocalRuntimeSnapshot;
      })
      .then((data) => {
        if (active) setLocalRuntime(data.codex);
      })
      .catch(() => {
        if (active) {
          setLocalRuntime({
            available: false,
            provider: "codex",
            status: "unavailable",
          });
        }
      });
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    let active = true;
    fetch("/api/demo/agent-board/repo-health", { cache: "no-store" })
      .then(async (res) => {
        if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
        return (await res.json()) as WorkbenchRepoHealthSnapshot;
      })
      .then((data) => {
        if (active) setRepoHealth(normalizeWorkbenchRepoHealth(data));
      })
      .catch(() => {
        if (active) {
          setRepoHealth({
            summary: { ready: false, status: "blocked", passed: 0, warnings: 0, failed: 1, total: 1 },
            repo: { local_path: "unavailable", dirty: false },
            checks: [
              {
                id: "repo_health",
                label: "Repo health",
                status: "fail",
                detail: "Repo health endpoint unavailable",
              },
            ],
          });
        }
      });
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    if (!selectedTask?.agent_task_id) {
      setSelectedRunDetail(null);
      setSelectedRunDetailPending(false);
      return;
    }
    let active = true;
    setSelectedRunDetailPending(true);
    fetch(`/api/demo/agent-board/tasks/${selectedTask.id}/run`, { cache: "no-store" })
      .then(async (res) => {
        if (!res.ok) throw new Error(`Run detail endpoint returned ${res.status}`);
        return (await res.json()) as WorkbenchRunDetail;
      })
      .then((data) => {
        if (active) setSelectedRunDetail(normalizeWorkbenchRunDetail(data));
      })
      .catch(() => {
        if (active) setSelectedRunDetail(null);
      })
      .finally(() => {
        if (active) setSelectedRunDetailPending(false);
      });
    return () => {
      active = false;
    };
  }, [selectedTask?.agent_task_id, selectedTask?.id]);

  const handleApprovalAction = useCallback(async (approval: WorkbenchApproval, action: "approve" | "request-changes") => {
    const actionKey = `${approval.id}:${action}`;
    setPendingAction(actionKey);
    setError(null);
    try {
      const res = await fetch(`/api/demo/agent-board/approvals/${approval.id}/${action}`, {
        cache: "no-store",
        method: "POST",
      });
      if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
      setSnapshot(normalizeWorkbenchSnapshot((await res.json()) as WorkbenchSnapshot));
      setActionNotice(action === "approve" ? `Approved ${approval.task_key}` : `Requested changes on ${approval.task_key}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unknown error");
    } finally {
      setPendingAction(null);
    }
  }, []);

  const handleCreateTicket = useCallback(async (input: { title: string; assignee: string; project: string; priority: string }) => {
    if (!input.title) return;
    setPendingAction("create-ticket");
    setError(null);
    try {
      const res = await fetch("/api/demo/agent-board/tasks", {
        body: JSON.stringify({
          assignee: input.assignee,
          priority: input.priority,
          project: input.project,
          title: input.title,
        }),
        cache: "no-store",
        headers: { "Content-Type": "application/json" },
        method: "POST",
      });
      if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
      const nextSnapshot = normalizeWorkbenchSnapshot((await res.json()) as WorkbenchSnapshot);
      setSnapshot(nextSnapshot);
      setActionNotice(`Created ${nextSnapshot.activity[0]?.task_key ?? "ticket"}`);
      setIsCreatingTicket(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unknown error");
    } finally {
      setPendingAction(null);
    }
  }, []);

  const handleDispatchCodexRun = useCallback(async () => {
    if (!agentPreflight.ready) {
      setError(agentPreflight.statusLabel);
      return;
    }
    setPendingAction("dispatch-codex");
    setError(null);
    try {
      const res = await fetch("/api/demo/agent-board/dispatch-codex", {
        body: JSON.stringify({}),
        cache: "no-store",
        headers: { "Content-Type": "application/json" },
        method: "POST",
      });
      if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
      const dispatch = (await res.json()) as WorkbenchDispatchResponse;
      setActionNotice(`Dispatched ${dispatch.issue_key} to ${dispatch.agent_name} (${dispatch.task_status})`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unknown error");
    } finally {
      setPendingAction(null);
    }
  }, [agentPreflight]);

  const handleClearLocalDone = useCallback(async () => {
    setPendingAction("clear-local-done");
    setError(null);
    try {
      const res = await fetch("/api/demo/agent-board/local-done/clear", {
        cache: "no-store",
        method: "POST",
      });
      if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
      const nextSnapshot = normalizeWorkbenchSnapshot((await res.json()) as WorkbenchSnapshot);
      setSnapshot(nextSnapshot);
      setActionNotice("Cleared local Done tickets");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unknown error");
    } finally {
      setPendingAction(null);
    }
  }, []);

  const handleClearLocalSmoke = useCallback(async () => {
    setPendingAction("clear-local-smoke");
    setError(null);
    try {
      const res = await fetch("/api/demo/agent-board/local-smoke/clear", {
        cache: "no-store",
        method: "POST",
      });
      if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
      const nextSnapshot = normalizeWorkbenchSnapshot((await res.json()) as WorkbenchSnapshot);
      setSnapshot(nextSnapshot);
      setActionNotice("Cleared local smoke tickets");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unknown error");
    } finally {
      setPendingAction(null);
    }
  }, []);

  const handleArchiveTask = useCallback(async (task: WorkbenchTask) => {
    setPendingAction(`archive:${task.id}`);
    setError(null);
    try {
      const res = await fetch(`/api/demo/agent-board/tasks/${task.id}/archive`, {
        cache: "no-store",
        method: "POST",
      });
      if (!res.ok) throw new Error(`Archive endpoint returned ${res.status}`);
      const nextSnapshot = normalizeWorkbenchSnapshot((await res.json()) as WorkbenchSnapshot);
      setSnapshot(nextSnapshot);
      setSelectedTask((current) => (current?.id === task.id ? null : current));
      setActionNotice(`Archived ${task.key} from the active board`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unknown error");
    } finally {
      setPendingAction(null);
    }
  }, []);

  const handleDropTask = useCallback(async (taskID: string, targetColumnID: string) => {
    if (!snapshot) return;

    let movingTask: WorkbenchTask | null = null;
    let sourceColumnID: string | null = null;
    for (const column of snapshot.columns) {
      const task = column.tasks.find((candidate) => candidate.id === taskID);
      if (task) {
        movingTask = task;
        sourceColumnID = column.id;
        break;
      }
    }
    if (!movingTask || !sourceColumnID || sourceColumnID === targetColumnID) {
      setDraggingTaskID(null);
      return;
    }

    const targetColumn = snapshot.columns.find((column) => column.id === targetColumnID);
    if (!targetColumn) return;

    setDraggingTaskID(null);
    if (targetColumnID === "running" && !agentPreflight.ready) {
      setError(agentPreflight.statusLabel);
      return;
    }
    setPendingAction(`move:${taskID}`);
    setError(null);
    try {
      if (targetColumnID === "running") {
        const res = await fetch(`/api/demo/agent-board/tasks/${taskID}/start-codex`, {
          cache: "no-store",
          method: "POST",
        });
        if (!res.ok) throw new Error(`Start Codex endpoint returned ${res.status}`);
        const start = (await res.json()) as WorkbenchStartTaskResponse;
        const nextSnapshot = normalizeWorkbenchSnapshot(start.snapshot);
        setSnapshot(nextSnapshot);
        const startedTask = nextSnapshot.columns.flatMap((column) => column.tasks).find((task) => task.id === taskID) ?? movingTask;
        setSelectedTask((current) => (current?.id === taskID ? startedTask : current));
        setActionNotice(`Started ${movingTask.key} as ${start.dispatch.issue_key} (${start.dispatch.task_status})`);
        return;
      }

      const res = await fetch(`/api/demo/agent-board/tasks/${taskID}/move`, {
        body: JSON.stringify({ column_id: targetColumnID }),
        cache: "no-store",
        headers: { "Content-Type": "application/json" },
        method: "POST",
      });
      if (!res.ok) throw new Error(`Demo endpoint returned ${res.status}`);
      const nextSnapshot = normalizeWorkbenchSnapshot((await res.json()) as WorkbenchSnapshot);
      setSnapshot(nextSnapshot);
      const movedTask = nextSnapshot.columns.flatMap((column) => column.tasks).find((task) => task.id === taskID) ?? movingTask;
      setSelectedTask((current) => (current?.id === taskID ? movedTask : current));
      setActionNotice(`Moved ${movingTask.key} to ${targetColumn.label}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unknown error");
    } finally {
      setPendingAction(null);
    }
  }, [agentPreflight, snapshot]);

  const activeAgentLabel = useMemo(() => {
    if (!snapshot) return "";
    return `${snapshot.summary.active_agents} active agents`;
  }, [snapshot]);

  if (error) return <ErrorState message={error} onRetry={loadSnapshot} />;
  if (!snapshot) return <LoadingState />;

  return (
    <main className="min-h-screen bg-[#f4f2ed] text-zinc-950">
      <div className="grid min-h-screen grid-cols-[72px_minmax(0,1fr)_340px]">
        <nav className="flex flex-col items-center border-r border-zinc-300 bg-zinc-950 py-4 text-zinc-300">
          <div className="flex size-10 items-center justify-center rounded-md bg-amber-300 font-semibold text-zinc-950">M</div>
          <div className="mt-8 flex flex-col gap-3">
            <div className="flex size-9 items-center justify-center rounded-md bg-zinc-800 text-amber-200"><CheckCircle2 className="size-4" /></div>
            <div className="flex size-9 items-center justify-center rounded-md text-zinc-500"><Bot className="size-4" /></div>
            <div className="flex size-9 items-center justify-center rounded-md text-zinc-500"><Clock className="size-4" /></div>
          </div>
        </nav>

        <section className="min-w-0 overflow-hidden">
          <header className="border-b border-zinc-300 bg-[#fbfaf7] px-6 py-5">
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div>
                <div className="text-xs font-semibold uppercase tracking-[0.14em] text-zinc-500">Local no-auth workbench</div>
                <h1 className="mt-2 text-2xl font-semibold tracking-normal text-zinc-950">{snapshot.workspace.name}</h1>
                <p className="mt-2 max-w-2xl text-sm leading-6 text-zinc-600">
                  Workflow-state board with agents treated as visible assignees, capacity signals, and human approval gates.
                </p>
                <div className="mt-3 inline-flex rounded-full border border-zinc-300 bg-white px-2.5 py-1 text-xs font-semibold text-zinc-600">
                  Demo board with local Codex runtime dispatch
                </div>
                <LocalRuntimePanel runtime={localRuntime} />
                <RepoIntegrationPanel health={repoHealth} />
                <AgentPreflightPanel
                  preflight={agentPreflight}
                  allowDirtyCheckoutOverride={allowDirtyCheckoutOverride}
                  onAllowDirtyCheckoutOverrideChange={setAllowDirtyCheckoutOverride}
                />
              </div>
              <div className="space-y-3">
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                  <SummaryMetric label="Agents" value={activeAgentLabel} tone="text-emerald-700" />
                  <SummaryMetric label="WIP" value={`${snapshot.summary.wip_current}/${snapshot.summary.wip_limit}`} />
                  <SummaryMetric label="Blocked" value={String(snapshot.summary.blocked)} tone="text-red-700" />
                  <SummaryMetric label="Review" value={String(snapshot.summary.review_waiting)} tone="text-amber-700" />
                </div>
                <button
                  type="button"
                  onClick={() => setIsCreatingTicket(true)}
                  className="inline-flex w-full items-center justify-center gap-2 rounded-md bg-zinc-950 px-3 py-2 text-sm font-semibold text-white hover:bg-zinc-800"
                >
                  <Plus className="size-4" />
                  New ticket
                </button>
                <button
                  type="button"
                  onClick={handleDispatchCodexRun}
                  disabled={!agentPreflight.ready || pendingAction === "dispatch-codex"}
                  title={agentPreflight.ready ? "Dispatch a no-auth Workbench Codex run" : agentPreflight.statusLabel}
                  className="inline-flex w-full items-center justify-center gap-2 rounded-md border border-zinc-300 bg-white px-3 py-2 text-sm font-semibold text-zinc-800 hover:bg-zinc-50 disabled:cursor-not-allowed disabled:text-zinc-400"
                >
                  {pendingAction === "dispatch-codex" ? <Loader2 className="size-4 animate-spin" /> : <Bot className="size-4" />}
                  Dispatch Codex run
                </button>
                {localDoneTaskCount > 0 ? (
                  <button
                    type="button"
                    onClick={handleClearLocalDone}
                    disabled={pendingAction === "clear-local-done"}
                    title="Clear local-only smoke tickets from Done"
                    className="inline-flex w-full items-center justify-center gap-2 rounded-md border border-zinc-300 bg-white px-3 py-2 text-sm font-semibold text-zinc-800 hover:bg-zinc-50 disabled:cursor-not-allowed disabled:text-zinc-400"
                  >
                    {pendingAction === "clear-local-done" ? <Loader2 className="size-4 animate-spin" /> : <Trash2 className="size-4" />}
                    Clear local Done
                  </button>
                ) : null}
                {localSmokeTaskCount > 0 ? (
                  <button
                    type="button"
                    onClick={handleClearLocalSmoke}
                    disabled={pendingAction === "clear-local-smoke"}
                    title="Clear local-only smoke tickets from the board"
                    className="inline-flex w-full items-center justify-center gap-2 rounded-md border border-zinc-300 bg-white px-3 py-2 text-sm font-semibold text-zinc-800 hover:bg-zinc-50 disabled:cursor-not-allowed disabled:text-zinc-400"
                  >
                    {pendingAction === "clear-local-smoke" ? <Loader2 className="size-4 animate-spin" /> : <Trash2 className="size-4" />}
                    Clear local Smoke
                  </button>
                ) : null}
              </div>
            </div>
            {actionNotice ? (
              <div role="status" className="mt-4 rounded-md border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm font-semibold text-emerald-800">
                {actionNotice}
              </div>
            ) : null}
          </header>

          <div className="h-[calc(100vh-132px)] overflow-x-auto overflow-y-hidden p-4">
            <div className="grid h-full min-w-[980px] grid-cols-5 gap-3">
              {snapshot.columns.map((column) => (
                <WorkbenchColumnView
                  key={column.id}
                  column={column}
                  draggingTaskID={draggingTaskID}
                  onDragTask={setDraggingTaskID}
                  onDropTask={handleDropTask}
                  onOpenTask={setSelectedTask}
                  onArchiveTask={handleArchiveTask}
                  pendingAction={pendingAction}
                />
              ))}
            </div>
          </div>
        </section>

        <ActivityRail
          activity={snapshot.activity}
          approvals={snapshot.approvals}
          tasks={snapshot.columns.flatMap((column) => column.tasks)}
          pendingAction={pendingAction}
          onApprovalAction={handleApprovalAction}
        />
      </div>
      {isCreatingTicket ? <NewTicketDialog onClose={() => setIsCreatingTicket(false)} onCreate={handleCreateTicket} /> : null}
      {selectedTask ? (
        <TaskDetailDrawer
          task={selectedTask}
          runDetail={selectedRunDetail}
          runDetailPending={selectedRunDetailPending}
          onClose={() => {
            setSelectedTask(null);
            setSelectedRunDetail(null);
          }}
        />
      ) : null}
    </main>
  );
}
