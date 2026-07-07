import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AgenticBoardPage } from "./agentic-board-page";

const snapshot = {
  workspace: { name: "Atlas Project", slug: "workbench" },
  summary: {
    active_agents: 3,
    wip_current: 0,
    wip_limit: 10,
    blocked: 0,
    review_waiting: 0,
  },
  columns: [
    {
      id: "ready",
      label: "Ready",
      tasks: [],
    },
    {
      id: "assigned",
      label: "Assigned",
      tasks: [],
    },
    {
      id: "running",
      label: "Running",
      tasks: [],
    },
    {
      id: "review",
      label: "Review",
      tasks: [],
    },
    {
      id: "done",
      label: "Done",
      tasks: [],
    },
  ],
  activity: [],
  approvals: [],
};

const snapshotWithRunningTask = {
  ...snapshot,
  summary: { ...snapshot.summary, wip_current: 1, review_waiting: 1 },
  columns: snapshot.columns.map((column) =>
    column.id === "running"
      ? {
          ...column,
          tasks: [
            {
              id: "task-2",
              key: "MUL-4102",
              title: "Implement agent progress rail",
              project: "Workbench",
              priority: "Urgent",
              status: "running",
              review_required: true,
              assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "running" }],
            },
          ],
        }
      : column,
  ),
  activity: [
    {
      id: "activity-1",
      agent: "Codex",
      task_key: "MUL-4102",
      summary: "Writing implementation plan",
      state: "running",
      time: "Just now",
    },
  ],
  approvals: [
    {
      id: "approval-1",
      title: "Review generated migration",
      task_key: "MUL-4102",
      requested_by: "Codex",
      reason: "Touches backend routes",
    },
  ],
};

const snapshotWithReadyTask = {
  ...snapshot,
  summary: { ...snapshot.summary, wip_current: 1 },
  columns: snapshot.columns.map((column) =>
    column.id === "ready"
      ? {
          ...column,
          tasks: [
            {
              id: "task-1",
              key: "MUL-4101",
              title: "Draft project board affordances",
              project: "Workbench",
              priority: "High",
              status: "ready",
              review_required: false,
              assignees: [{ type: "human", name: "Kai", initials: "K", state: "available" }],
            },
          ],
        }
      : column,
  ),
};

const snapshotWithLocalDoneTask = {
  ...snapshot,
  columns: snapshot.columns.map((column) =>
    column.id === "done"
      ? {
          ...column,
          tasks: [
            {
              id: "task-local-smoke",
              key: "MUL-4998",
              title: "Smoke test ticket",
              project: "Workbench",
              priority: "Medium",
              status: "done",
              review_required: true,
              assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "queued" }],
            },
          ],
        }
      : column,
  ),
};

const snapshotWithLocalSmokeTasks = {
  ...snapshot,
  columns: snapshot.columns.map((column) => {
    if (column.id === "review") {
      return {
        ...column,
        tasks: [
          {
            id: "task-local-smoke",
            key: "MUL-4998",
            title: "Smoke test ticket 1781140095018",
            project: "Workbench",
            priority: "Medium",
            status: "review",
            review_required: true,
            assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "queued" }],
          },
          {
            id: "task-durable-smoke",
            key: "MUL-4999",
            title: "Smoke test ticket 1781155653344",
            project: "Workbench",
            priority: "Low",
            status: "review",
            issue_id: "issue-4999",
            agent_task_id: "queue-4999",
            agent_task_status: "running",
            review_required: false,
            assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "running" }],
          },
        ],
      };
    }
    return column;
  }),
};

const runtimeSnapshot = {
  codex: {
    available: true,
    id: "runtime-codex",
    workspace_id: "workspace-1",
    daemon_id: "daemon-local",
    name: "Codex (AZGTLZDEVWIN07)",
    provider: "codex",
    status: "online",
    last_seen_at: "2026-06-03T08:21:36Z",
  },
};

const offlineRuntimeSnapshot = {
  codex: {
    ...runtimeSnapshot.codex,
    available: false,
    status: "offline",
    last_seen_at: "2026-06-03T07:21:36Z",
  },
};

const repoHealthSnapshot = {
  summary: {
    ready: true,
    status: "ready",
    passed: 6,
    warnings: 0,
    failed: 0,
    total: 6,
  },
  repo: {
    local_path: "/home/kwang/projects/demo-repository",
    configured_remote_url: "https://github.com/GTLAW-PlatOps/demo-repository",
    remote_url: "git@github.com:GTLAW-PlatOps/demo-repository.git",
    github_repo: "GTLAW-PlatOps/demo-repository",
    branch: "main",
    head_sha: "abc1234",
    dirty: false,
  },
  checks: [
    { id: "local_directory", label: "Local directory", status: "pass", detail: "/home/kwang/projects/demo-repository" },
    { id: "git_worktree", label: "Git worktree", status: "pass", detail: "Git root detected" },
    { id: "github_remote", label: "GitHub remote", status: "pass", detail: "GTLAW-PlatOps/demo-repository" },
    { id: "repo_binding", label: "Repo binding", status: "pass", detail: "Matches configured project repo" },
    { id: "working_tree", label: "Working tree", status: "pass", detail: "Clean working tree" },
    { id: "codex_runtime", label: "Codex runtime", status: "pass", detail: "Codex (AZGTLZDEVWIN07)" },
  ],
};

const warningRepoHealthSnapshot = {
  ...repoHealthSnapshot,
  summary: {
    ready: true,
    status: "warning",
    passed: 4,
    warnings: 2,
    failed: 0,
    total: 6,
  },
  repo: {
    ...repoHealthSnapshot.repo,
    branch: "codex/wor-4-library-frontend",
    head_sha: "2aeb38e",
    dirty: true,
  },
  checks: [
    ...repoHealthSnapshot.checks.filter((check) => check.id !== "working_tree" && check.id !== "codex_runtime"),
    {
      id: "working_tree",
      label: "Working tree",
      status: "warn",
      detail: "Local changes are present",
    },
    {
      id: "codex_runtime",
      label: "Codex runtime",
      status: "warn",
      detail: "No online local Codex runtime",
    },
  ],
};

const dirtyRepoHealthSnapshot = {
  ...repoHealthSnapshot,
  summary: {
    ready: true,
    status: "warning",
    passed: 5,
    warnings: 1,
    failed: 0,
    total: 6,
  },
  repo: {
    ...repoHealthSnapshot.repo,
    branch: "codex/kev-35-space-website",
    dirty: true,
  },
  checks: [
    ...repoHealthSnapshot.checks.filter((check) => check.id !== "working_tree"),
    {
      id: "working_tree",
      label: "Working tree",
      status: "warn",
      detail: "Local changes are present",
    },
  ],
};

const blockedRepoHealthSnapshot = {
  ...repoHealthSnapshot,
  summary: {
    ready: false,
    status: "blocked",
    passed: 3,
    warnings: 0,
    failed: 1,
    total: 4,
  },
  checks: [
    {
      id: "repo_binding",
      label: "Repo binding",
      status: "fail",
      detail: "Configured project repo does not match checkout remote",
    },
  ],
};

describe("AgenticBoardPage", () => {
  beforeEach(() => {
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => {
        if (url === "/api/demo/agent-board/local-runtime") {
          return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
        }
        if (url === "/api/demo/agent-board/repo-health") {
          return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
        }
        return Promise.resolve({
          ok: true,
          json: async () => snapshot,
        });
      }),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it("renders workflow columns, agent assignees, and approval rail from the demo endpoint", async () => {
    render(<AgenticBoardPage />);

    expect(await screen.findByRole("heading", { name: /Atlas Project/i })).toBeInTheDocument();
    expect(screen.getByText("Ready")).toBeInTheDocument();
    expect(screen.getByText("Running")).toBeInTheDocument();
    expect(screen.queryByText("Implement agent progress rail")).not.toBeInTheDocument();
    expect(screen.queryByText("Review generated migration")).not.toBeInTheDocument();
    expect(screen.getByText("3 active agents")).toBeInTheDocument();

    await waitFor(() => {
      expect(fetch).toHaveBeenCalledWith("/api/demo/agent-board", {
        cache: "no-store",
      });
      expect(fetch).toHaveBeenCalledWith("/api/demo/agent-board/local-runtime", {
        cache: "no-store",
      });
      expect(fetch).toHaveBeenCalledWith("/api/demo/agent-board/repo-health", {
        cache: "no-store",
      });
    });
  });

  it("renders local Codex runtime readiness from the backend", async () => {
    render(<AgenticBoardPage />);

    expect(await screen.findByText("Local Codex runtime")).toBeInTheDocument();
    expect(screen.getAllByText("Codex (AZGTLZDEVWIN07)").length).toBeGreaterThan(0);
    expect(screen.getByText("online")).toBeInTheDocument();
    expect(screen.getByText("daemon-local")).toBeInTheDocument();
  });

  it("renders repo integration health from the backend", async () => {
    render(<AgenticBoardPage />);

    expect(await screen.findByText("Managed project repo")).toBeInTheDocument();
    expect(screen.getAllByText("GTLAW-PlatOps/demo-repository").length).toBeGreaterThan(0);
    expect(screen.getByText("main @ abc1234")).toBeInTheDocument();
    expect(screen.getByText("GitHub remote")).toBeInTheDocument();
    expect(screen.getByText("Repo binding")).toBeInTheDocument();
    expect(screen.getByText("Clean working tree")).toBeInTheDocument();
    expect(screen.getAllByText("ready").length).toBeGreaterThan(0);
  });

  it("renders when the backend returns null approval arrays", async () => {
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      return Promise.resolve({
        ok: true,
        json: async () => ({ ...snapshot, approvals: null }),
      });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<AgenticBoardPage />);

    expect(await screen.findByRole("heading", { name: /Atlas Project/i })).toBeInTheDocument();
    expect(screen.getByText("Human gates")).toBeInTheDocument();
    expect(screen.queryByText("Review generated migration")).not.toBeInTheDocument();
  });

  it("opens a task detail drawer from a board card", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => {
        if (url === "/api/demo/agent-board/local-runtime") {
          return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
        }
        if (url === "/api/demo/agent-board/repo-health") {
          return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
        }
        return Promise.resolve({ ok: true, json: async () => snapshotWithRunningTask });
      }),
    );
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    await user.click(await screen.findByRole("button", { name: /Open MUL-4102 details/i }));

    const dialog = screen.getByRole("dialog", { name: /MUL-4102 details/i });
    expect(dialog).toBeInTheDocument();
    expect(within(dialog).getByText("Implement agent progress rail")).toBeInTheDocument();
    expect(within(dialog).getByText("Current state")).toBeInTheDocument();
    expect(within(dialog).getByText("running")).toBeInTheDocument();
    expect(within(dialog).getByText("Assignees")).toBeInTheDocument();
  });

  it("shows lifecycle feedback directly on a running board card", async () => {
    const lifecycleSnapshot = {
      ...snapshotWithRunningTask,
      columns: snapshotWithRunningTask.columns.map((column) =>
        column.id === "running"
          ? {
              ...column,
              tasks: column.tasks.map((task) => ({
                ...task,
                agent_task_id: "agent-task-real-1",
                agent_task_status: "running",
                lifecycle: {
                  stage_id: "pr_opened",
                  stage_label: "PR opened",
                  state: "waiting",
                  status: "pending",
                  detail: "No pull request artifact recorded yet",
                  latest_message: "Waiting on browser validation before opening the draft PR.",
                  latest_message_time: "2026-06-03T08:24:00Z",
                  latest_message_age_seconds: 960,
                  stale: true,
                  current: true,
                },
              })),
            }
          : column,
      ),
    };
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => {
        if (url === "/api/demo/agent-board/local-runtime") {
          return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
        }
        if (url === "/api/demo/agent-board/repo-health") {
          return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
        }
        return Promise.resolve({ ok: true, json: async () => lifecycleSnapshot });
      }),
    );
    render(<AgenticBoardPage />);

    const card = await screen.findByLabelText("Task MUL-4102");
    expect(within(card).getByText("PR opened")).toBeInTheDocument();
    expect(within(card).getByText("pending")).toBeInTheDocument();
    expect(within(card).getByText("Waiting on browser validation before opening the draft PR.")).toBeInTheDocument();
    expect(within(card).getByText("No update for 16m")).toBeInTheDocument();
  });

  it("loads run lifecycle, artifacts, usage, and policy gates in the task detail drawer", async () => {
    const runningTask = {
      id: "task-2",
      key: "MUL-4102",
      title: "Implement agent progress rail",
      project: "Workbench",
      priority: "Urgent",
      status: "running",
      issue_id: "issue-1",
      issue_key: "MUL-4112",
      agent_task_id: "agent-task-real-1",
      agent_task_status: "completed",
      runtime_id: "runtime-codex",
      runtime_name: "Codex (AZGTLZDEVWIN07)",
      review_required: false,
      assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "completed" }],
    };
    const runSnapshot = {
      ...snapshot,
      columns: snapshot.columns.map((column) => (column.id === "running" ? { ...column, tasks: [runningTask] } : column)),
    };
    const runDetail = {
      run_id: "c5e343a0-b417-421b-8ed9-de4ca42a3d6a",
      task: runningTask,
      issue: { id: "issue-1", key: "MUL-4112", title: "[MUL-4102] Implement agent progress rail", status: "in_review" },
      agent: { id: "agent-codex", name: "Codex" },
      runtime: { id: "runtime-codex", name: "Codex (AZGTLZDEVWIN07)", status: "online" },
      timeline: [
        { id: "queued", label: "Queued", state: "queued", status: "complete", time: "2026-06-03T08:21:36Z", detail: "Task entered the agent queue" },
        {
          id: "initializing",
          label: "Initializing",
          state: "running",
          status: "complete",
          time: "2026-06-03T08:21:36Z",
          detail: "Initializer confirmed repo binding, branch policy, worktree policy, token budget, and final-report contract",
        },
        {
          id: "initialized",
          label: "Initialized",
          state: "running",
          status: "complete",
          time: "2026-06-03T08:21:37Z",
          detail: "Initializer created isolated worktree /tmp/multica-worktrees/kev-26-run-detail",
        },
        { id: "claimed", label: "Claimed", state: "running", status: "complete", time: "2026-06-03T08:21:37Z", detail: "Runtime claimed the queued task" },
        { id: "started", label: "Started", state: "running", status: "complete", time: "2026-06-03T08:21:38Z", detail: "Agent execution started" },
        { id: "repo_action", label: "Repo action", state: "running", status: "complete", detail: "/tmp/multica-worktrees/kev-26-run-detail" },
        { id: "file_write", label: "File write", state: "running", status: "complete", detail: "README.md" },
        { id: "commit_created", label: "Commit created", state: "running", status: "complete", detail: "8c436a7" },
        { id: "branch_pushed", label: "Branch pushed", state: "running", status: "complete", detail: "kev-26-run-detail" },
        { id: "validation_passed", label: "Validation passed", state: "running", status: "complete", detail: "pnpm test -- workbench" },
        { id: "pr_opened", label: "PR opened", state: "reviewer", status: "complete", detail: "https://github.com/GTLAW-PlatOps/demo-repository/pull/14" },
        { id: "issue_moved_to_review", label: "Issue moved to review", state: "reviewer", status: "complete", detail: "issue-1" },
        { id: "completed", label: "Completed", state: "done", status: "complete", time: "2026-06-03T08:30:00Z", detail: "Run finished" },
      ],
      artifacts: [
        { type: "worktree", label: "Worktree", value: "/tmp/multica-worktrees/kev-26-run-detail" },
        { type: "branch", label: "Branch", value: "kev-26-run-detail" },
        { type: "pull_request", label: "Draft PR", value: "14", url: "https://github.com/GTLAW-PlatOps/demo-repository/pull/14" },
        { type: "validation", label: "Validation", value: "pnpm test -- workbench" },
        { type: "external_checks", label: "External checks", value: "Auto Assign workflow failed on the PR event" },
      ],
      usage: [
        {
          provider: "codex",
          model: "gpt-5.5",
          input_tokens: 94626,
          output_tokens: 773,
          cache_read_tokens: 74752,
          cache_write_tokens: 0,
        },
      ],
      usage_summary: {
        input_tokens: 94626,
        output_tokens: 773,
        cache_read_tokens: 74752,
        cache_write_tokens: 0,
        total_tokens: 170151,
      },
      policy_gates: [
        {
          id: "initializer_ready",
          label: "Run initializer prepared workspace",
          status: "pass",
          detail: "Initializer bound repo, prepared isolated worktree /tmp/multica-worktrees/kev-26-run-detail, and attached policy gates before agent execution",
          applied: true,
        },
        { id: "repo_binding", label: "Explicit repo binding", status: "pass", detail: "https://github.com/GTLAW-PlatOps/demo-repository", applied: true },
        { id: "isolated_worktree", label: "Isolated worktree per run", status: "pass", detail: "/tmp/multica-worktrees/kev-26-run-detail", applied: true },
        { id: "external_checks_review", label: "External checks need review", status: "warn", detail: "Auto Assign workflow failed on the PR event", applied: true },
      ],
      latest_message: {
        type: "assistant",
        content: "Waiting on browser validation before opening the draft PR.",
        time: "2026-06-03T08:24:00Z",
        age_seconds: 960,
        stale: true,
      },
      final_report: "Final report: opened draft PR #14 and ran pnpm test -- workbench.",
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/tasks/task-2/run") {
        return Promise.resolve({ ok: true, json: async () => runDetail });
      }
      return Promise.resolve({ ok: true, json: async () => runSnapshot });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    await user.click(await screen.findByRole("button", { name: /Open MUL-4102 details/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/tasks/task-2/run", { cache: "no-store" });
    });
    const dialog = screen.getByRole("dialog", { name: /MUL-4102 details/i });
    expect(await within(dialog).findByText("Run timeline")).toBeInTheDocument();
    expect(within(dialog).getByRole("link", { name: "c5e343a0-b417-421b-8ed9-de4ca42a3d6a" })).toHaveAttribute(
      "href",
      "/api/workbench/runs/c5e343a0-b417-421b-8ed9-de4ca42a3d6a",
    );
    expect(within(dialog).getByText("Run initializer")).toBeInTheDocument();
    expect(within(dialog).getAllByText("Initializer confirmed repo binding, branch policy, worktree policy, token budget, and final-report contract").length).toBeGreaterThan(0);
    expect(within(dialog).getAllByText("Initializer created isolated worktree /tmp/multica-worktrees/kev-26-run-detail").length).toBeGreaterThan(0);
    expect(within(dialog).getByText("Queued")).toBeInTheDocument();
    expect(within(dialog).getAllByText("Initializing").length).toBeGreaterThan(0);
    expect(within(dialog).getAllByText("Initialized").length).toBeGreaterThan(0);
    expect(within(dialog).getByText("File write")).toBeInTheDocument();
    expect(within(dialog).getByText("Commit created")).toBeInTheDocument();
    expect(within(dialog).getByText("Branch pushed")).toBeInTheDocument();
    expect(within(dialog).getByText("Validation passed")).toBeInTheDocument();
    expect(within(dialog).getByText("PR opened")).toBeInTheDocument();
    expect(within(dialog).getByText("Issue moved to review")).toBeInTheDocument();
    expect(within(dialog).getAllByText("/tmp/multica-worktrees/kev-26-run-detail").length).toBeGreaterThan(0);
    expect(within(dialog).getAllByText("kev-26-run-detail").length).toBeGreaterThan(0);
    expect(within(dialog).getAllByText("pnpm test -- workbench").length).toBeGreaterThan(0);
    expect(within(dialog).getByText("External checks")).toBeInTheDocument();
    expect(within(dialog).getAllByText("Auto Assign workflow failed on the PR event").length).toBeGreaterThan(0);
    expect(within(dialog).getByText("94,626")).toBeInTheDocument();
    expect(within(dialog).getByText("74,752")).toBeInTheDocument();
    expect(within(dialog).getByText("gpt-5.5")).toBeInTheDocument();
    expect(within(dialog).getAllByText("Run initializer prepared workspace").length).toBeGreaterThan(0);
    expect(within(dialog).getByText("Isolated worktree per run")).toBeInTheDocument();
    expect(within(dialog).getByText("External checks need review")).toBeInTheDocument();
    expect(within(dialog).getByText("Latest agent message")).toBeInTheDocument();
    expect(within(dialog).getByText("Waiting on browser validation before opening the draft PR.")).toBeInTheDocument();
    expect(within(dialog).getByText("No update for 16m")).toBeInTheDocument();
    expect(within(dialog).getByText("Final report: opened draft PR #14 and ran pnpm test -- workbench.")).toBeInTheDocument();
  });

  it("archives durable Review tickets from the active board without using local cleanup", async () => {
    const reviewTask = {
      id: "task-4112",
      key: "MUL-4112",
      title: "Review archived run evidence",
      project: "Workbench",
      priority: "High",
      status: "review",
      issue_id: "issue-4112",
      issue_key: "MUL-4112",
      agent_task_id: "agent-task-4112",
      agent_task_status: "completed",
      runtime_id: "runtime-codex",
      runtime_name: "Codex (AZGTLZDEVWIN07)",
      review_required: true,
      assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "completed" }],
    };
    const reviewSnapshot = {
      ...snapshot,
      summary: { ...snapshot.summary, wip_current: 1, review_waiting: 1 },
      columns: snapshot.columns.map((column) => (column.id === "review" ? { ...column, tasks: [reviewTask] } : column)),
    };
    const archivedSnapshot = {
      ...snapshot,
      activity: [
        {
          id: "activity-archive-task-4112",
          agent: "You",
          task_key: "MUL-4112",
          summary: "Archived MUL-4112 from the active board",
          state: "done",
          time: "Just now",
        },
      ],
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/tasks/task-4112/archive") {
        return Promise.resolve({ ok: true, json: async () => archivedSnapshot });
      }
      return Promise.resolve({ ok: true, json: async () => reviewSnapshot });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    const card = await screen.findByLabelText("Task MUL-4112");
    await user.click(within(card).getByRole("button", { name: /Archive MUL-4112/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/tasks/task-4112/archive", {
        cache: "no-store",
        method: "POST",
      });
    });
    expect(screen.queryByLabelText("Task MUL-4112")).not.toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Archived MUL-4112 from the active board");
  });

  it("clears local-only Done tickets without moving durable run cards", async () => {
    const clearedSnapshot = {
      ...snapshotWithLocalDoneTask,
      columns: snapshotWithLocalDoneTask.columns.map((column) => (column.id === "done" ? { ...column, tasks: [] } : column)),
      activity: [
        {
          id: "activity-clear-local-done",
          agent: "You",
          task_key: "Done",
          summary: "Cleared 1 local Done ticket",
          state: "done",
          time: "Just now",
        },
      ],
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/local-done/clear") {
        return Promise.resolve({ ok: true, json: async () => clearedSnapshot });
      }
      return Promise.resolve({ ok: true, json: async () => snapshotWithLocalDoneTask });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    expect(await screen.findByText("Smoke test ticket")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Clear local Done/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/local-done/clear", {
        cache: "no-store",
        method: "POST",
      });
    });
    expect(screen.queryByText("Smoke test ticket")).not.toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Cleared local Done tickets");
  });

  it("clears local smoke tickets without removing durable smoke runs", async () => {
    const clearedSnapshot = {
      ...snapshotWithLocalSmokeTasks,
      columns: snapshotWithLocalSmokeTasks.columns.map((column) =>
        column.id === "review"
          ? {
              ...column,
              tasks: column.tasks.filter((task) => task.id !== "task-local-smoke"),
            }
          : column,
      ),
      activity: [
        {
          id: "activity-clear-local-smoke",
          agent: "You",
          task_key: "Smoke",
          summary: "Cleared 1 local smoke ticket",
          state: "done",
          time: "Just now",
        },
      ],
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/local-smoke/clear") {
        return Promise.resolve({ ok: true, json: async () => clearedSnapshot });
      }
      return Promise.resolve({ ok: true, json: async () => snapshotWithLocalSmokeTasks });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    expect(await screen.findByText("Smoke test ticket 1781140095018")).toBeInTheDocument();
    expect(screen.getByText("Smoke test ticket 1781155653344")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Clear local Smoke/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/local-smoke/clear", {
        cache: "no-store",
        method: "POST",
      });
    });
    expect(screen.queryByText("Smoke test ticket 1781140095018")).not.toBeInTheDocument();
    expect(screen.getByText("Smoke test ticket 1781155653344")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Cleared local smoke tickets");
  });

  it("posts approval actions and refreshes the board from the returned snapshot", async () => {
    const approvedSnapshot = {
      ...snapshotWithRunningTask,
      summary: { ...snapshotWithRunningTask.summary, review_waiting: 0 },
      approvals: [],
      activity: [
        {
          id: "activity-approved",
          agent: "You",
          task_key: "MUL-4102",
          summary: "Human gate approved",
          state: "done",
          time: "Just now",
        },
      ],
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/approvals/approval-1/approve") {
        return Promise.resolve({ ok: true, json: async () => approvedSnapshot });
      }
      return Promise.resolve({ ok: true, json: async () => snapshotWithRunningTask });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();

    render(<AgenticBoardPage />);

    await user.click(await screen.findByRole("button", { name: /Approve MUL-4102/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/approvals/approval-1/approve", {
        cache: "no-store",
        method: "POST",
      });
    });
    expect(await screen.findByText("Human gate approved")).toBeInTheDocument();
    expect(screen.getByText("Approved MUL-4102")).toBeInTheDocument();
    expect(screen.queryByText("Review generated migration")).not.toBeInTheDocument();
  });

  it("creates a new ticket from the board header", async () => {
    const createdSnapshot = {
      ...snapshot,
      summary: { ...snapshot.summary, wip_current: 8 },
      columns: snapshot.columns.map((column) =>
        column.id === "ready"
          ? {
              ...column,
              tasks: [
                ...column.tasks,
                {
                  id: "task-4108",
                  key: "MUL-4108",
                  title: "Investigate flaky local runtime",
                  project: "Workbench",
                  priority: "Medium",
                  status: "ready",
                  review_required: false,
                  assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "queued" }],
                },
              ],
            }
          : column,
      ),
      activity: [
        {
          id: "activity-created-4108",
          agent: "You",
          task_key: "MUL-4108",
          summary: "Created MUL-4108: Investigate flaky local runtime",
          state: "queued",
          time: "Just now",
        },
        ...snapshot.activity,
      ],
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/tasks") {
        return Promise.resolve({ ok: true, json: async () => createdSnapshot });
      }
      return Promise.resolve({ ok: true, json: async () => snapshot });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    await user.click(await screen.findByRole("button", { name: /New ticket/i }));
    const dialog = screen.getByRole("dialog", { name: /New ticket/i });
    await user.type(within(dialog).getByLabelText("Title"), "Investigate flaky local runtime");
    await user.selectOptions(within(dialog).getByLabelText("Assignee"), "Codex");
    await user.click(within(dialog).getByRole("button", { name: /Create ticket/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/tasks", {
        body: JSON.stringify({
          assignee: "Codex",
          priority: "Medium",
          project: "Workbench",
          title: "Investigate flaky local runtime",
        }),
        cache: "no-store",
        headers: { "Content-Type": "application/json" },
        method: "POST",
      });
    });
    const readyColumn = screen.getByRole("region", { name: /Ready column/i });
    expect(within(readyColumn).getByText("Investigate flaky local runtime")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Created MUL-4108");
  });

  it("dispatches a real local Codex run from the board header", async () => {
    const dispatchResponse = {
      issue_id: "issue-1",
      issue_key: "MUL-4111",
      task_id: "task-real-1",
      task_status: "queued",
      agent_id: "agent-codex",
      agent_name: "deep",
      runtime_id: "runtime-codex",
      runtime_name: "Codex (AZGTLZDEVWIN07)",
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/dispatch-codex") {
        return Promise.resolve({ ok: true, json: async () => dispatchResponse });
      }
      return Promise.resolve({ ok: true, json: async () => snapshot });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    await user.click(await screen.findByRole("button", { name: /Dispatch Codex run/i }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/dispatch-codex", {
        body: JSON.stringify({}),
        cache: "no-store",
        headers: { "Content-Type": "application/json" },
        method: "POST",
      });
    });
    expect(screen.getByRole("status")).toHaveTextContent("Dispatched MUL-4111 to deep");
    expect(screen.getByRole("status")).toHaveTextContent("queued");
  });

  it("surfaces agent orchestration preflight and blocks dispatch when required gates fail", async () => {
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => offlineRuntimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => warningRepoHealthSnapshot });
      }
      return Promise.resolve({ ok: true, json: async () => snapshot });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    expect(await screen.findByText("Agent orchestration preflight")).toBeInTheDocument();
    expect(screen.getByText("Blocked: Codex runtime offline")).toBeInTheDocument();
    expect(screen.getByText("Runtime availability")).toBeInTheDocument();
    expect(screen.getByText("Dirty checkout guard")).toBeInTheDocument();
    expect(screen.getByText("Agent initializer")).toBeInTheDocument();
    expect(screen.getByText("Running agent")).toBeInTheDocument();

    const dispatchButton = screen.getByRole("button", { name: /Dispatch Codex run/i });
    expect(dispatchButton).toBeDisabled();
    await user.click(dispatchButton);
    expect(fetchMock).not.toHaveBeenCalledWith(
      "/api/demo/agent-board/dispatch-codex",
      expect.anything(),
    );
  });

  it("moves a task when dropped into a workflow column", async () => {
    const readyTask = snapshotWithReadyTask.columns[0]?.tasks[0];
    if (!readyTask) throw new Error("Expected seed snapshot to include a ready task");
    const movedTask = {
      ...readyTask,
      status: "review",
      review_required: true,
    };
    const movedSnapshot = {
      ...snapshotWithReadyTask,
      columns: snapshotWithReadyTask.columns.map((column) => {
        if (column.id === "ready") return { ...column, tasks: [] };
        if (column.id === "review") return { ...column, tasks: [movedTask] };
        return column;
      }),
      activity: [
        {
          id: "activity-moved-task-1-review",
          agent: "You",
          task_key: "MUL-4101",
          summary: "Moved MUL-4101 to Review",
          state: "running",
          time: "Just now",
        },
        ...snapshotWithReadyTask.activity,
      ],
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/tasks/task-1/move") {
        return Promise.resolve({ ok: true, json: async () => movedSnapshot });
      }
      return Promise.resolve({ ok: true, json: async () => snapshotWithReadyTask });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<AgenticBoardPage />);

    await screen.findByRole("button", { name: /Open MUL-4101 details/i });
    const card = screen.getByLabelText("Task MUL-4101");
    const reviewColumn = screen.getByRole("region", { name: /Review column/i });
    const dataTransfer = {
      data: new Map<string, string>(),
      setData(type: string, value: string) {
        this.data.set(type, value);
      },
      getData(type: string) {
        return this.data.get(type) ?? "";
      },
      dropEffect: "",
      effectAllowed: "",
    };

    fireEvent.dragStart(card, { dataTransfer });
    fireEvent.dragOver(reviewColumn, { dataTransfer });
    fireEvent.drop(reviewColumn, { dataTransfer });

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/tasks/task-1/move", {
        body: JSON.stringify({ column_id: "review" }),
        cache: "no-store",
        headers: { "Content-Type": "application/json" },
        method: "POST",
      });
    });
    expect(await within(reviewColumn).findByText("Draft project board affordances")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Moved MUL-4101 to Review");
  });

  it("starts Codex when a task is dropped into the running column", async () => {
    const readyTask = {
      ...snapshotWithReadyTask.columns[0]!.tasks[0]!,
      assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "queued" }],
    };
    const startedTask = {
      ...readyTask,
      status: "running",
      issue_id: "issue-real-1",
      issue_key: "MUL-4112",
      agent_task_id: "agent-task-real-1",
      agent_task_status: "queued",
      runtime_id: "runtime-codex",
      runtime_name: "Codex (AZGTLZDEVWIN07)",
      assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "queued" }],
    };
    const startedSnapshot = {
      ...snapshotWithReadyTask,
      columns: snapshotWithReadyTask.columns.map((column) => {
        if (column.id === "ready") return { ...column, tasks: [] };
        if (column.id === "running") return { ...column, tasks: [startedTask] };
        return column;
      }),
      activity: [
        {
          id: "activity-started-task-1",
          agent: "Codex",
          task_key: "MUL-4101",
          summary: "Started Codex for MUL-4101 as MUL-4112 (queued)",
          state: "running",
          time: "Just now",
        },
      ],
    };
    const startResponse = {
      snapshot: startedSnapshot,
      dispatch: {
        issue_id: "issue-real-1",
        issue_key: "MUL-4112",
        task_id: "agent-task-real-1",
        task_status: "queued",
        agent_id: "agent-codex",
        agent_name: "Codex",
        runtime_id: "runtime-codex",
        runtime_name: "Codex (AZGTLZDEVWIN07)",
      },
    };
    const readySnapshot = {
      ...snapshotWithReadyTask,
      columns: snapshotWithReadyTask.columns.map((column) => (column.id === "ready" ? { ...column, tasks: [readyTask] } : column)),
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/tasks/task-1/start-codex") {
        return Promise.resolve({ ok: true, json: async () => startResponse });
      }
      return Promise.resolve({ ok: true, json: async () => readySnapshot });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<AgenticBoardPage />);

    await screen.findByRole("button", { name: /Open MUL-4101 details/i });
    const card = screen.getByLabelText("Task MUL-4101");
    const runningColumn = screen.getByRole("region", { name: /Running column/i });
    const dataTransfer = {
      data: new Map<string, string>(),
      setData(type: string, value: string) {
        this.data.set(type, value);
      },
      getData(type: string) {
        return this.data.get(type) ?? "";
      },
      dropEffect: "",
      effectAllowed: "",
    };

    fireEvent.dragStart(card, { dataTransfer });
    fireEvent.dragOver(runningColumn, { dataTransfer });
    fireEvent.drop(runningColumn, { dataTransfer });

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/tasks/task-1/start-codex", {
        cache: "no-store",
        method: "POST",
      });
    });
    expect(await within(runningColumn).findByText("Draft project board affordances")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Started MUL-4101 as MUL-4112");
    expect(screen.getByText("agent-task-real-1")).toBeInTheDocument();
  });

  it("blocks starting Codex from a dirty managed repo until the operator overrides it", async () => {
    const readyTask = snapshotWithReadyTask.columns[0]!.tasks[0]!;
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => dirtyRepoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/tasks/task-1/start-codex") {
        return Promise.resolve({ ok: true, json: async () => ({}) });
      }
      return Promise.resolve({ ok: true, json: async () => snapshotWithReadyTask });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<AgenticBoardPage />);

    expect(await screen.findByText("Blocked: Managed checkout is dirty; resolve changes or enable the dirty checkout override")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Dispatch Codex run/i })).toBeDisabled();

    const card = screen.getByLabelText(`Task ${readyTask.key}`);
    const runningColumn = screen.getByRole("region", { name: /Running column/i });
    const dataTransfer = {
      data: new Map<string, string>(),
      setData(type: string, value: string) {
        this.data.set(type, value);
      },
      getData(type: string) {
        return this.data.get(type) ?? "";
      },
      dropEffect: "",
      effectAllowed: "",
    };

    fireEvent.dragStart(card, { dataTransfer });
    fireEvent.dragOver(runningColumn, { dataTransfer });
    fireEvent.drop(runningColumn, { dataTransfer });

    expect(await screen.findByText("Blocked: Managed checkout is dirty; resolve changes or enable the dirty checkout override")).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalledWith(
      "/api/demo/agent-board/tasks/task-1/start-codex",
      expect.anything(),
    );
  });

  it("allows dirty managed repo starts only after explicit operator override", async () => {
    const readyTask = snapshotWithReadyTask.columns[0]!.tasks[0]!;
    const startedSnapshot = {
      ...snapshotWithReadyTask,
      columns: snapshotWithReadyTask.columns.map((column) => {
        if (column.id === "ready") return { ...column, tasks: [] };
        if (column.id === "running") {
          return {
            ...column,
            tasks: [
              {
                ...readyTask,
                status: "running",
                issue_id: "issue-real-1",
                issue_key: "MUL-4112",
                agent_task_id: "agent-task-real-1",
                agent_task_status: "queued",
                runtime_id: "runtime-codex",
                runtime_name: "Codex (AZGTLZDEVWIN07)",
              },
            ],
          };
        }
        return column;
      }),
    };
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => dirtyRepoHealthSnapshot });
      }
      if (url === "/api/demo/agent-board/tasks/task-1/start-codex") {
        return Promise.resolve({
          ok: true,
          json: async () => ({
            snapshot: startedSnapshot,
            dispatch: {
              issue_id: "issue-real-1",
              issue_key: "MUL-4112",
              task_id: "agent-task-real-1",
              task_status: "queued",
              agent_id: "agent-codex",
              agent_name: "Codex",
              runtime_id: "runtime-codex",
              runtime_name: "Codex (AZGTLZDEVWIN07)",
            },
          }),
        });
      }
      return Promise.resolve({ ok: true, json: async () => snapshotWithReadyTask });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<AgenticBoardPage />);

    const override = await screen.findByRole("checkbox", { name: /Allow dirty checkout override/i });
    await user.click(override);
    expect(screen.getByText("Ready with warnings")).toBeInTheDocument();

    const card = screen.getByLabelText(`Task ${readyTask.key}`);
    const runningColumn = screen.getByRole("region", { name: /Running column/i });
    const dataTransfer = {
      data: new Map<string, string>(),
      setData(type: string, value: string) {
        this.data.set(type, value);
      },
      getData(type: string) {
        return this.data.get(type) ?? "";
      },
      dropEffect: "",
      effectAllowed: "",
    };

    fireEvent.dragStart(card, { dataTransfer });
    fireEvent.dragOver(runningColumn, { dataTransfer });
    fireEvent.drop(runningColumn, { dataTransfer });

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/demo/agent-board/tasks/task-1/start-codex", {
        cache: "no-store",
        method: "POST",
      });
    });
    expect(screen.getByRole("status")).toHaveTextContent("Started MUL-4101 as MUL-4112");
  });

  it("polls active Codex tasks so queued cards show running status", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const queuedTask = {
      ...snapshotWithReadyTask.columns[0]!.tasks[0]!,
      status: "running",
      agent_task_id: "agent-task-real-1",
      agent_task_status: "queued",
      issue_key: "MUL-4112",
      runtime_name: "Codex (AZGTLZDEVWIN07)",
      assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "queued" }],
    };
    const runningTask = {
      ...queuedTask,
      agent_task_status: "running",
      assignees: [{ type: "agent", name: "Codex", initials: "CX", state: "running" }],
    };
    const queuedSnapshot = {
      ...snapshotWithReadyTask,
      columns: snapshotWithReadyTask.columns.map((column) => (column.id === "running" ? { ...column, tasks: [queuedTask] } : { ...column, tasks: [] })),
    };
    const runningSnapshot = {
      ...queuedSnapshot,
      columns: snapshotWithReadyTask.columns.map((column) => (column.id === "running" ? { ...column, tasks: [runningTask] } : { ...column, tasks: [] })),
    };
    let boardReads = 0;
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      boardReads += 1;
      return Promise.resolve({ ok: true, json: async () => (boardReads === 1 ? queuedSnapshot : runningSnapshot) });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<AgenticBoardPage />);

    expect(await screen.findByText("agent-task-real-1")).toBeInTheDocument();
    expect(screen.getByText("(queued)")).toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(5_000);

    expect(await screen.findByText("(running)")).toBeInTheDocument();
  });

  it("shows a retryable error state when the demo endpoint fails", async () => {
    let boardCalls = 0;
    const fetchMock = vi.fn((url: string) => {
      if (url === "/api/demo/agent-board/local-runtime") {
        return Promise.resolve({ ok: true, json: async () => runtimeSnapshot });
      }
      if (url === "/api/demo/agent-board/repo-health") {
        return Promise.resolve({ ok: true, json: async () => repoHealthSnapshot });
      }
      boardCalls += 1;
      if (boardCalls === 1) {
        return Promise.resolve({ ok: false, status: 503 });
      }
      return Promise.resolve({ ok: true, json: async () => snapshot });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();

    render(<AgenticBoardPage />);

    expect(await screen.findByRole("heading", { name: /Workbench unavailable/i })).toBeInTheDocument();
    expect(screen.getByText(/Demo endpoint returned 503/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Retry loading workbench/i }));

    expect(await screen.findByRole("heading", { name: /Atlas Project/i })).toBeInTheDocument();
  });

  it("renders board skeleton columns while loading", () => {
    vi.stubGlobal("fetch", vi.fn().mockReturnValue(new Promise(() => {})));

    render(<AgenticBoardPage />);

    expect(screen.getByText("Loading workbench board")).toBeInTheDocument();
    expect(screen.getAllByTestId("workbench-skeleton-column")).toHaveLength(5);
  });
});
