package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/issueposition"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

type agentBoardDemoResponse struct {
	Workspace agentBoardDemoWorkspace  `json:"workspace"`
	Summary   agentBoardDemoSummary    `json:"summary"`
	Columns   []agentBoardDemoColumn   `json:"columns"`
	Activity  []agentBoardDemoActivity `json:"activity"`
	Approvals []agentBoardDemoApproval `json:"approvals"`
}

type agentBoardDemoWorkspace struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type agentBoardDemoSummary struct {
	ActiveAgents  int `json:"active_agents"`
	WIPCurrent    int `json:"wip_current"`
	WIPLimit      int `json:"wip_limit"`
	Blocked       int `json:"blocked"`
	ReviewWaiting int `json:"review_waiting"`
}

type agentBoardDemoColumn struct {
	ID    string               `json:"id"`
	Label string               `json:"label"`
	Tasks []agentBoardDemoTask `json:"tasks"`
}

type agentBoardDemoTask struct {
	ID              string                   `json:"id"`
	Key             string                   `json:"key"`
	Title           string                   `json:"title"`
	Project         string                   `json:"project"`
	Priority        string                   `json:"priority"`
	Status          string                   `json:"status"`
	IssueID         string                   `json:"issue_id,omitempty"`
	IssueKey        string                   `json:"issue_key,omitempty"`
	AgentTaskID     string                   `json:"agent_task_id,omitempty"`
	AgentTaskStatus string                   `json:"agent_task_status,omitempty"`
	RuntimeID       string                   `json:"runtime_id,omitempty"`
	RuntimeName     string                   `json:"runtime_name,omitempty"`
	ReviewRequired  bool                     `json:"review_required"`
	BlockedReason   string                   `json:"blocked_reason,omitempty"`
	Assignees       []agentBoardDemoAssignee `json:"assignees"`
	Lifecycle       *agentBoardDemoLifecycle `json:"lifecycle,omitempty"`
}

type agentBoardDemoAssignee struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Initials string `json:"initials"`
	State    string `json:"state"`
}

type agentBoardDemoActivity struct {
	ID      string `json:"id"`
	Agent   string `json:"agent"`
	TaskKey string `json:"task_key"`
	Summary string `json:"summary"`
	State   string `json:"state"`
	Time    string `json:"time"`
}

type agentBoardDemoApproval struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	TaskKey     string `json:"task_key"`
	RequestedBy string `json:"requested_by"`
	Reason      string `json:"reason"`
}

type agentBoardDemoCreateTaskRequest struct {
	Title    string `json:"title"`
	Project  string `json:"project"`
	Priority string `json:"priority"`
	Assignee string `json:"assignee"`
}

type agentBoardDemoMoveTaskRequest struct {
	ColumnID string `json:"column_id"`
}

type agentBoardDemoDispatchRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type agentBoardDemoDispatchResponse struct {
	IssueID    string `json:"issue_id"`
	IssueKey   string `json:"issue_key"`
	TaskID     string `json:"task_id"`
	TaskStatus string `json:"task_status"`
	AgentID    string `json:"agent_id"`
	AgentName  string `json:"agent_name"`
	RuntimeID  string `json:"runtime_id"`
	Runtime    string `json:"runtime_name"`
}

type agentBoardDemoStartTaskResponse struct {
	Snapshot agentBoardDemoResponse         `json:"snapshot"`
	Dispatch agentBoardDemoDispatchResponse `json:"dispatch"`
}

type agentBoardDemoLocalRuntimeResponse struct {
	Codex agentBoardDemoLocalRuntime `json:"codex"`
}

type agentBoardDemoRepoHealthResponse struct {
	Summary agentBoardDemoRepoHealthSummary `json:"summary"`
	Repo    agentBoardDemoRepoHealthRepo    `json:"repo"`
	Checks  []agentBoardDemoRepoHealthCheck `json:"checks"`
}

type agentBoardDemoRepoHealthSummary struct {
	Ready    bool   `json:"ready"`
	Status   string `json:"status"`
	Passed   int    `json:"passed"`
	Warnings int    `json:"warnings"`
	Failed   int    `json:"failed"`
	Total    int    `json:"total"`
}

type agentBoardDemoRepoHealthRepo struct {
	LocalPath           string `json:"local_path"`
	ConfiguredRemoteURL string `json:"configured_remote_url,omitempty"`
	RemoteURL           string `json:"remote_url,omitempty"`
	GitHubRepo          string `json:"github_repo,omitempty"`
	Branch              string `json:"branch,omitempty"`
	HeadSHA             string `json:"head_sha,omitempty"`
	Dirty               bool   `json:"dirty"`
}

type agentBoardDemoRepoHealthCheck struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type agentBoardDemoLocalRuntime struct {
	Available bool   `json:"available"`
	ID        string `json:"id,omitempty"`
	Workspace string `json:"workspace_id,omitempty"`
	DaemonID  string `json:"daemon_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Provider  string `json:"provider"`
	Status    string `json:"status"`
	LastSeen  string `json:"last_seen_at,omitempty"`
}

type agentBoardDemoRunDetailResponse struct {
	RunID         string                    `json:"run_id,omitempty"`
	Task          agentBoardDemoTask        `json:"task"`
	Issue         agentBoardDemoRunIssue    `json:"issue"`
	Agent         agentBoardDemoRunActor    `json:"agent"`
	Runtime       agentBoardDemoRunActor    `json:"runtime"`
	Timeline      []agentBoardDemoRunEvent  `json:"timeline"`
	Artifacts     []agentBoardDemoArtifact  `json:"artifacts"`
	Usage         []agentBoardDemoUsage     `json:"usage"`
	UsageSummary  agentBoardDemoUsageTotals `json:"usage_summary"`
	PolicyGates   []agentBoardDemoPolicy    `json:"policy_gates"`
	LatestMessage *agentBoardDemoRunMessage `json:"latest_message,omitempty"`
	FinalReport   string                    `json:"final_report,omitempty"`
	FailureReason string                    `json:"failure_reason,omitempty"`
}

type agentBoardDemoRunIssue struct {
	ID     string `json:"id,omitempty"`
	Key    string `json:"key,omitempty"`
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
}

type agentBoardDemoRunActor struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Status string `json:"status,omitempty"`
}

type agentBoardDemoRunMessage struct {
	Type       string `json:"type"`
	Content    string `json:"content"`
	Time       string `json:"time"`
	AgeSeconds int64  `json:"age_seconds"`
	Stale      bool   `json:"stale"`
}

type agentBoardDemoLifecycle struct {
	StageID                 string `json:"stage_id"`
	StageLabel              string `json:"stage_label"`
	State                   string `json:"state"`
	Status                  string `json:"status"`
	Detail                  string `json:"detail,omitempty"`
	Time                    string `json:"time,omitempty"`
	LatestMessage           string `json:"latest_message,omitempty"`
	LatestMessageTime       string `json:"latest_message_time,omitempty"`
	LatestMessageAgeSeconds int64  `json:"latest_message_age_seconds,omitempty"`
	Stale                   bool   `json:"stale"`
	Current                 bool   `json:"current"`
}

type agentBoardDemoRunEvent struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Time    string `json:"time,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Current bool   `json:"current,omitempty"`
}

type agentBoardDemoArtifact struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Value string `json:"value"`
	URL   string `json:"url,omitempty"`
}

type agentBoardDemoUsage struct {
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	InputTokens      int64  `json:"input_tokens"`
	OutputTokens     int64  `json:"output_tokens"`
	CacheReadTokens  int64  `json:"cache_read_tokens"`
	CacheWriteTokens int64  `json:"cache_write_tokens"`
}

type agentBoardDemoUsageTotals struct {
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	CacheReadTokens  int64 `json:"cache_read_tokens"`
	CacheWriteTokens int64 `json:"cache_write_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

type agentBoardDemoPolicy struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Status  string `json:"status"`
	Detail  string `json:"detail"`
	Applied bool   `json:"applied"`
}

type agentBoardDemoStoreState struct {
	mu                 sync.Mutex
	snapshot           agentBoardDemoResponse
	nextNumber         int
	nextActivityNumber int
}

type agentBoardDemoTaskRuntimeStatus struct {
	AgentTaskID   string
	Status        string
	Error         string
	FailureReason string
}

var errAgentBoardDemoCodexRuntimeUnavailable = errors.New("no online Codex runtime with an active agent")

var agentBoardDemoStore = newAgentBoardDemoStore()
var agentBoardDemoHydrateDurableRuns = true

const (
	defaultAgentBoardDemoProjectRepoPath = "/home/kwang/projects/demo-repository"
	defaultAgentBoardDemoProjectRepoURL  = "https://github.com/GTLAW-PlatOps/demo-repository"
	agentBoardDemoProjectTitle           = "Workbench demo-repository"
)

func (h *Handler) GetAgentBoardDemo(w http.ResponseWriter, r *http.Request) {
	if agentBoardDemoHydrateDurableRuns {
		if err := h.hydrateAgentBoardDemoDurableRuns(r.Context()); err != nil {
			slog.Warn("workbench board durable run hydration failed", "error", err)
		}
	}
	if err := h.refreshAgentBoardDemoTaskStatuses(r.Context()); err != nil {
		slog.Warn("workbench board task status refresh failed", "error", err)
	}
	writeJSON(w, http.StatusOK, agentBoardDemoStore.Snapshot())
}

func (h *Handler) GetAgentBoardDemoLocalRuntime(w http.ResponseWriter, r *http.Request) {
	resp, err := h.readAgentBoardDemoLocalRuntime(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "runtime readiness unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) GetAgentBoardDemoRepoHealth(w http.ResponseWriter, r *http.Request) {
	resp := h.readAgentBoardDemoRepoHealth(r.Context())
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) GetAgentBoardDemoTaskRun(w http.ResponseWriter, r *http.Request) {
	taskID := agentBoardDemoTaskIDFromPath(r.URL.Path, "/run")
	if agentBoardDemoHydrateDurableRuns {
		if err := h.hydrateAgentBoardDemoDurableRuns(r.Context()); err != nil {
			slog.Warn("workbench run detail durable run hydration failed", "error", err)
		}
	}
	if err := h.refreshAgentBoardDemoTaskStatuses(r.Context()); err != nil {
		slog.Warn("workbench run detail task status refresh failed", "error", err)
	}
	boardTask, ok := agentBoardDemoStore.FindTask(taskID)
	if !ok {
		var err error
		boardTask, ok, err = h.loadAgentBoardDemoTaskByDemoID(r.Context(), taskID)
		if err != nil {
			slog.Warn("workbench archived run detail lookup failed", "task_id", taskID, "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "run detail unavailable"})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
			return
		}
	}

	resp, err := h.readAgentBoardDemoRunDetail(r.Context(), boardTask)
	if err != nil {
		slog.Warn("workbench run detail read failed",
			"board_task_id", boardTask.ID,
			"agent_task_id", boardTask.AgentTaskID,
			"error", err,
		)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "run detail unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) GetWorkbenchAgentRun(w http.ResponseWriter, r *http.Request) {
	runUUID, ok := parseUUIDOrBadRequest(w, chi.URLParam(r, "id"), "run id")
	if !ok {
		return
	}
	resp, err := h.readAgentBoardDemoRunLedgerDetail(r.Context(), runUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
			return
		}
		slog.Warn("workbench run ledger read failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "run detail unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) CreateAgentBoardDemoTask(w http.ResponseWriter, r *http.Request) {
	var input agentBoardDemoCreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	resp, ok := agentBoardDemoStore.CreateTask(input)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title is required"})
		return
	}

	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) MoveAgentBoardDemoTask(w http.ResponseWriter, r *http.Request) {
	taskID := agentBoardDemoTaskIDFromPath(r.URL.Path, "/move")
	var input agentBoardDemoMoveTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	task, found := agentBoardDemoStore.FindTask(taskID)
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task or target column not found"})
		return
	}
	if err := h.persistAgentBoardDemoTaskMove(r.Context(), task, input.ColumnID); err != nil {
		slog.Warn("persist agent board demo move failed", "error", err, "task_id", taskID, "column_id", input.ColumnID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to persist task move"})
		return
	}

	resp, ok := agentBoardDemoStore.MoveTask(taskID, input.ColumnID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task or target column not found"})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) ArchiveAgentBoardDemoTask(w http.ResponseWriter, r *http.Request) {
	taskID := agentBoardDemoTaskIDFromPath(r.URL.Path, "/archive")
	task, found := agentBoardDemoStore.FindTask(taskID)
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	if task.IssueID == "" || task.AgentTaskID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only durable agent run tickets can be archived"})
		return
	}
	if task.Status != "review" && task.Status != "done" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "only review or done tickets can be archived"})
		return
	}
	if err := h.persistAgentBoardDemoTaskArchive(r.Context(), task); err != nil {
		slog.Warn("persist agent board demo archive failed", "error", err, "task_id", taskID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to archive task"})
		return
	}
	resp, ok := agentBoardDemoStore.ArchiveTask(taskID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) ClearAgentBoardDemoLocalDoneTasks(w http.ResponseWriter, r *http.Request) {
	resp, cleared := agentBoardDemoStore.ClearLocalDoneTasks()
	if cleared == 0 {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) ClearAgentBoardDemoLocalSmokeTasks(w http.ResponseWriter, r *http.Request) {
	resp, cleared := agentBoardDemoStore.ClearLocalSmokeTasks()
	if cleared == 0 {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) persistAgentBoardDemoTaskMove(ctx context.Context, task agentBoardDemoTask, targetColumnID string) error {
	if h.DB == nil || task.IssueID == "" {
		return nil
	}
	var issueStatus string
	switch strings.TrimSpace(targetColumnID) {
	case "done":
		issueStatus = "done"
	case "review":
		issueStatus = "in_review"
	default:
		return nil
	}
	_, err := h.DB.Exec(ctx, `
		UPDATE issue
		SET status = $2,
		    updated_at = now()
		WHERE id = $1
	`, parseUUID(task.IssueID), issueStatus)
	return err
}

func (h *Handler) persistAgentBoardDemoTaskArchive(ctx context.Context, task agentBoardDemoTask) error {
	if h.DB == nil || task.IssueID == "" {
		return nil
	}
	_, err := h.DB.Exec(ctx, `
		UPDATE issue
		SET status = 'cancelled',
		    updated_at = now()
		WHERE id = $1
	`, parseUUID(task.IssueID))
	return err
}

func (h *Handler) StartAgentBoardDemoTask(w http.ResponseWriter, r *http.Request) {
	taskID := agentBoardDemoTaskIDFromPath(r.URL.Path, "/start-codex")
	boardTask, ok := agentBoardDemoStore.FindTask(taskID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}

	repoPath := configuredAgentBoardDemoProjectRepoPath(".")
	repoURL := configuredAgentBoardDemoProjectRepoURL()
	dispatchInput := agentBoardDemoDispatchRequest{
		Title: "[" + boardTask.Key + "] " + boardTask.Title,
		Description: strings.Join([]string{
			"Workbench board task " + boardTask.Key + ".",
			"Requested work: " + boardTask.Title,
			"Managed project repo path: " + repoPath,
			"Managed project repo remote: " + repoURL,
			"Use the managed project checkout for any file changes. If changes are made and GitHub auth is available, push the branch and open a draft GitHub PR. If PR creation is blocked, leave a concise status update with the branch, diff summary, validation performed, and the exact blocker.",
			"Agent orchestration stages:",
			"Agent initializer: read the ticket intent, confirm repo binding, branch policy, worktree policy, token budget, and final-report contract before making changes.",
			"Harness setup: create or reuse an isolated task worktree, inspect the managed repo state, and record the branch/worktree context in the run evidence.",
			"Running agent: restate the assignment in the first status update, implement only the requested change, and keep validation tied to the definition of done.",
			"PR and feedback: push the task branch, open a draft PR for code changes, summarize changed files and validation, and return the reviewer next step.",
			"Final report must include these lines when available: Branch:, Commit:, Changed files:, Validation:, Draft PR:, Reviewer next step:.",
		}, "\n"),
	}

	dispatch, err := h.dispatchAgentBoardDemoCodexTask(r.Context(), dispatchInput)
	if err != nil {
		slog.Warn("workbench board task codex start failed",
			"board_task_id", boardTask.ID,
			"board_task_key", boardTask.Key,
			"repo_path", repoPath,
			"error", err,
		)
		status := http.StatusInternalServerError
		if errors.Is(err, errAgentBoardDemoCodexRuntimeUnavailable) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	snapshot, ok := agentBoardDemoStore.MarkTaskStarted(taskID, dispatch)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}

	slog.Info("workbench board task dispatched to codex",
		"board_task_id", boardTask.ID,
		"board_task_key", boardTask.Key,
		"issue_id", dispatch.IssueID,
		"issue_key", dispatch.IssueKey,
		"agent_task_id", dispatch.TaskID,
		"agent_task_status", dispatch.TaskStatus,
		"runtime_id", dispatch.RuntimeID,
		"runtime_name", dispatch.Runtime,
		"repo_path", repoPath,
	)

	writeJSON(w, http.StatusCreated, agentBoardDemoStartTaskResponse{
		Snapshot: snapshot,
		Dispatch: dispatch,
	})
}

func (h *Handler) DispatchAgentBoardDemoCodexTask(w http.ResponseWriter, r *http.Request) {
	var input agentBoardDemoDispatchRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
	}

	resp, err := h.dispatchAgentBoardDemoCodexTask(r.Context(), input)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errAgentBoardDemoCodexRuntimeUnavailable) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, resp)
}

func (h *Handler) ApproveAgentBoardDemoApproval(w http.ResponseWriter, r *http.Request) {
	approvalID := agentBoardDemoApprovalIDFromPath(r.URL.Path, "/approve")
	resp, ok := agentBoardDemoStore.MutateApproval(approvalID, "approve")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "approval not found"})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) RequestChangesAgentBoardDemoApproval(w http.ResponseWriter, r *http.Request) {
	approvalID := agentBoardDemoApprovalIDFromPath(r.URL.Path, "/request-changes")
	resp, ok := agentBoardDemoStore.MutateApproval(approvalID, "request_changes")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "approval not found"})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) readAgentBoardDemoLocalRuntime(ctx context.Context) (agentBoardDemoLocalRuntimeResponse, error) {
	resp := agentBoardDemoLocalRuntimeResponse{
		Codex: agentBoardDemoLocalRuntime{
			Available: false,
			Provider:  "codex",
			Status:    "missing",
		},
	}
	if h.DB == nil {
		return resp, nil
	}

	row := h.DB.QueryRow(ctx, `
		SELECT
			id::text,
			workspace_id::text,
			COALESCE(daemon_id, ''),
			name,
			provider,
			status,
			COALESCE(to_char(last_seen_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
		FROM agent_runtime
		WHERE provider = 'codex'
		ORDER BY
			CASE WHEN status = 'online' THEN 0 ELSE 1 END,
			last_seen_at DESC NULLS LAST,
			created_at DESC
		LIMIT 1
	`)
	var runtime agentBoardDemoLocalRuntime
	if err := row.Scan(
		&runtime.ID,
		&runtime.Workspace,
		&runtime.DaemonID,
		&runtime.Name,
		&runtime.Provider,
		&runtime.Status,
		&runtime.LastSeen,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return resp, nil
		}
		return resp, err
	}
	runtime.Available = runtime.Status == "online"
	resp.Codex = runtime
	return resp, nil
}

func (h *Handler) refreshAgentBoardDemoTaskStatuses(ctx context.Context) error {
	if h.DB == nil {
		return nil
	}
	snapshot := agentBoardDemoStore.Snapshot()
	taskIDs := make([]string, 0)
	taskUUIDs := make([]pgtype.UUID, 0)
	seen := make(map[string]struct{})
	for _, column := range snapshot.Columns {
		for _, task := range column.Tasks {
			if task.AgentTaskID == "" {
				continue
			}
			if _, ok := seen[task.AgentTaskID]; ok {
				continue
			}
			seen[task.AgentTaskID] = struct{}{}
			taskIDs = append(taskIDs, task.AgentTaskID)
			taskUUIDs = append(taskUUIDs, parseUUID(task.AgentTaskID))
		}
	}
	if len(taskIDs) == 0 {
		return nil
	}

	rows, err := h.DB.Query(ctx, `
		SELECT
			id::text,
			status,
			COALESCE(error, ''),
			COALESCE(failure_reason, '')
		FROM agent_task_queue
		WHERE id = ANY($1::uuid[])
	`, taskUUIDs)
	if err != nil {
		return err
	}
	defer rows.Close()

	statuses := make(map[string]agentBoardDemoTaskRuntimeStatus)
	for rows.Next() {
		var status agentBoardDemoTaskRuntimeStatus
		if err := rows.Scan(&status.AgentTaskID, &status.Status, &status.Error, &status.FailureReason); err != nil {
			return err
		}
		statuses[status.AgentTaskID] = status
	}
	if err := rows.Err(); err != nil {
		return err
	}
	agentBoardDemoStore.UpdateTaskRuntimeStatuses(statuses)
	return nil
}

func (h *Handler) hydrateAgentBoardDemoDurableRuns(ctx context.Context) error {
	if h.DB == nil {
		return nil
	}
	rows, err := h.DB.Query(ctx, `
		SELECT
			atq.id::text,
			atq.status,
			COALESCE(to_char(atq.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.dispatched_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.completed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(atq.error, ''),
			COALESCE(atq.failure_reason, ''),
			COALESCE(atq.session_id, ''),
			COALESCE(atq.work_dir, ''),
			COALESCE(atq.result::text, ''),
			i.id::text,
			i.workspace_id::text,
			i.title,
			i.status,
			i.priority,
			i.number,
			COALESCE(i.metadata::text, '{}'),
			a.id::text,
			a.name,
			ar.id::text,
			ar.name,
			ar.status,
			COALESCE(latest_message.type, ''),
			COALESCE(latest_message.content, ''),
			COALESCE(latest_message.created_at, ''),
			COALESCE(latest_message.age_seconds, 0)
		FROM agent_task_queue atq
		JOIN issue i ON i.id = atq.issue_id
		JOIN agent a ON a.id = atq.agent_id
		JOIN agent_runtime ar ON ar.id = atq.runtime_id
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(type, '') AS type,
				COALESCE(content, '') AS content,
				COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at,
				GREATEST(0, EXTRACT(EPOCH FROM (now() - created_at))::bigint) AS age_seconds
			FROM task_message
			WHERE task_id = atq.id AND COALESCE(content, '') <> ''
			ORDER BY seq DESC
			LIMIT 1
		) latest_message ON true
		WHERE i.title LIKE '[MUL-%]%'
		  AND i.status <> 'cancelled'
		ORDER BY atq.created_at DESC
		LIMIT 50
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	tasks := make([]agentBoardDemoTask, 0)
	for rows.Next() {
		var record agentBoardDemoRunTaskRecord
		var workspaceID, priority, metadataJSON string
		var latestType, latestContent, latestTime string
		var latestAgeSeconds int64
		var issueNumber int64
		if err := rows.Scan(
			&record.TaskID,
			&record.Status,
			&record.CreatedAt,
			&record.DispatchedAt,
			&record.StartedAt,
			&record.CompletedAt,
			&record.Error,
			&record.FailureReason,
			&record.SessionID,
			&record.WorkDir,
			&record.FinalReport,
			&record.IssueID,
			&workspaceID,
			&record.IssueTitle,
			&record.IssueStatus,
			&priority,
			&issueNumber,
			&metadataJSON,
			&record.AgentID,
			&record.AgentName,
			&record.RuntimeID,
			&record.RuntimeName,
			&record.RuntimeStatus,
			&latestType,
			&latestContent,
			&latestTime,
			&latestAgeSeconds,
		); err != nil {
			return err
		}
		key, title, ok := parseAgentBoardDemoIssueTitle(record.IssueTitle)
		if !ok {
			continue
		}
		metadata := parseAgentBoardDemoMetadata(metadataJSON)
		var latest *agentBoardDemoRunMessage
		if strings.TrimSpace(latestContent) != "" {
			latest = &agentBoardDemoRunMessage{
				Type:       latestType,
				Content:    latestContent,
				Time:       latestTime,
				AgeSeconds: latestAgeSeconds,
				Stale:      agentBoardDemoTaskStatusActive(record.Status) && latestAgeSeconds >= 15*60,
			}
		}
		finalReport := record.FinalReport
		if latest != nil {
			finalReport = firstNonEmpty(latest.Content, record.FinalReport)
		}
		timeline := buildAgentBoardDemoTimeline(record, metadata, finalReport)
		task := agentBoardDemoTask{
			ID:              agentBoardDemoTaskIDForKey(key),
			Key:             key,
			Title:           title,
			Project:         "Workbench",
			Priority:        agentBoardDemoPriorityLabel(priority),
			Status:          agentBoardDemoColumnForRun(record.IssueStatus, record.Status),
			IssueID:         record.IssueID,
			IssueKey:        h.getIssuePrefix(ctx, parseUUID(workspaceID)) + "-" + strconv.Itoa(int(issueNumber)),
			AgentTaskID:     record.TaskID,
			AgentTaskStatus: record.Status,
			RuntimeID:       record.RuntimeID,
			RuntimeName:     record.RuntimeName,
			ReviewRequired:  record.IssueStatus == "in_review",
			Lifecycle:       buildAgentBoardDemoLifecycle(timeline, latest),
			Assignees: []agentBoardDemoAssignee{{
				Type:     "agent",
				Name:     "Codex",
				Initials: "CX",
				State:    record.Status,
			}},
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	agentBoardDemoStore.UpsertDurableTasks(tasks)
	return nil
}

func (h *Handler) loadAgentBoardDemoTaskByDemoID(ctx context.Context, taskID string) (agentBoardDemoTask, bool, error) {
	if h.DB == nil {
		return agentBoardDemoTask{}, false, nil
	}
	key := strings.TrimPrefix(strings.TrimSpace(taskID), "task-")
	if key == "" {
		return agentBoardDemoTask{}, false, nil
	}
	var record agentBoardDemoRunTaskRecord
	var workspaceID, priority, metadataJSON string
	var latestType, latestContent, latestTime string
	var latestAgeSeconds int64
	var issueNumber int64
	err := h.DB.QueryRow(ctx, `
		SELECT
			atq.id::text,
			atq.status,
			COALESCE(to_char(atq.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.dispatched_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.completed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(atq.error, ''),
			COALESCE(atq.failure_reason, ''),
			COALESCE(atq.session_id, ''),
			COALESCE(atq.work_dir, ''),
			COALESCE(atq.result::text, ''),
			i.id::text,
			i.workspace_id::text,
			i.title,
			i.status,
			i.priority,
			i.number,
			COALESCE(i.metadata::text, '{}'),
			a.id::text,
			a.name,
			ar.id::text,
			ar.name,
			ar.status,
			COALESCE(latest_message.type, ''),
			COALESCE(latest_message.content, ''),
			COALESCE(latest_message.created_at, ''),
			COALESCE(latest_message.age_seconds, 0)
		FROM agent_task_queue atq
		JOIN issue i ON i.id = atq.issue_id
		JOIN agent a ON a.id = atq.agent_id
		JOIN agent_runtime ar ON ar.id = atq.runtime_id
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(type, '') AS type,
				COALESCE(content, '') AS content,
				COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at,
				GREATEST(0, EXTRACT(EPOCH FROM (now() - created_at))::bigint) AS age_seconds
			FROM task_message
			WHERE task_id = atq.id AND COALESCE(content, '') <> ''
			ORDER BY seq DESC
			LIMIT 1
		) latest_message ON true
		WHERE i.title LIKE $1
		ORDER BY atq.created_at DESC
		LIMIT 1
	`, "[MUL-"+key+"]%").Scan(
		&record.TaskID,
		&record.Status,
		&record.CreatedAt,
		&record.DispatchedAt,
		&record.StartedAt,
		&record.CompletedAt,
		&record.Error,
		&record.FailureReason,
		&record.SessionID,
		&record.WorkDir,
		&record.FinalReport,
		&record.IssueID,
		&workspaceID,
		&record.IssueTitle,
		&record.IssueStatus,
		&priority,
		&issueNumber,
		&metadataJSON,
		&record.AgentID,
		&record.AgentName,
		&record.RuntimeID,
		&record.RuntimeName,
		&record.RuntimeStatus,
		&latestType,
		&latestContent,
		&latestTime,
		&latestAgeSeconds,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return agentBoardDemoTask{}, false, nil
	}
	if err != nil {
		return agentBoardDemoTask{}, false, err
	}
	parsedKey, title, ok := parseAgentBoardDemoIssueTitle(record.IssueTitle)
	if !ok {
		return agentBoardDemoTask{}, false, nil
	}
	metadata := parseAgentBoardDemoMetadata(metadataJSON)
	var latest *agentBoardDemoRunMessage
	if strings.TrimSpace(latestContent) != "" {
		latest = &agentBoardDemoRunMessage{
			Type:       latestType,
			Content:    latestContent,
			Time:       latestTime,
			AgeSeconds: latestAgeSeconds,
			Stale:      agentBoardDemoTaskStatusActive(record.Status) && latestAgeSeconds >= 15*60,
		}
	}
	finalReport := record.FinalReport
	if latest != nil {
		finalReport = firstNonEmpty(latest.Content, record.FinalReport)
	}
	timeline := buildAgentBoardDemoTimeline(record, metadata, finalReport)
	return agentBoardDemoTask{
		ID:              agentBoardDemoTaskIDForKey(parsedKey),
		Key:             parsedKey,
		Title:           title,
		Project:         "Workbench",
		Priority:        agentBoardDemoPriorityLabel(priority),
		Status:          agentBoardDemoColumnForRun(record.IssueStatus, record.Status),
		IssueID:         record.IssueID,
		IssueKey:        h.getIssuePrefix(ctx, parseUUID(workspaceID)) + "-" + strconv.Itoa(int(issueNumber)),
		AgentTaskID:     record.TaskID,
		AgentTaskStatus: record.Status,
		RuntimeID:       record.RuntimeID,
		RuntimeName:     record.RuntimeName,
		ReviewRequired:  record.IssueStatus == "in_review",
		Lifecycle:       buildAgentBoardDemoLifecycle(timeline, latest),
		Assignees: []agentBoardDemoAssignee{{
			Type:     "agent",
			Name:     "Codex",
			Initials: "CX",
			State:    record.Status,
		}},
	}, true, nil
}

func (h *Handler) readAgentBoardDemoRunDetail(ctx context.Context, boardTask agentBoardDemoTask) (agentBoardDemoRunDetailResponse, error) {
	resp := agentBoardDemoRunDetailResponse{
		Task: boardTask,
		Issue: agentBoardDemoRunIssue{
			ID:  boardTask.IssueID,
			Key: boardTask.IssueKey,
		},
		Runtime: agentBoardDemoRunActor{
			ID:     boardTask.RuntimeID,
			Name:   boardTask.RuntimeName,
			Status: boardTask.AgentTaskStatus,
		},
		Timeline:    []agentBoardDemoRunEvent{},
		Artifacts:   []agentBoardDemoArtifact{},
		Usage:       []agentBoardDemoUsage{},
		PolicyGates: buildAgentBoardDemoPolicyGates(boardTask, nil, nil),
	}
	if boardTask.AgentTaskID == "" || h.DB == nil {
		resp.Timeline = buildAgentBoardDemoTimeline(agentBoardDemoRunTaskRecord{
			Status:    boardTask.Status,
			CreatedAt: "not started",
		}, map[string]string{})
		return resp, nil
	}

	record, metadata, err := h.loadAgentBoardDemoRunTaskRecord(ctx, boardTask.AgentTaskID)
	if err != nil {
		return resp, err
	}
	resp.Issue = agentBoardDemoRunIssue{
		ID:     record.IssueID,
		Key:    boardTask.IssueKey,
		Title:  record.IssueTitle,
		Status: record.IssueStatus,
	}
	resp.Agent = agentBoardDemoRunActor{
		ID:   record.AgentID,
		Name: record.AgentName,
	}
	resp.Runtime = agentBoardDemoRunActor{
		ID:     record.RuntimeID,
		Name:   record.RuntimeName,
		Status: record.RuntimeStatus,
	}
	resp.FailureReason = firstNonEmpty(record.FailureReason, record.Error)
	resp.LatestMessage = loadAgentBoardDemoLatestTaskMessage(ctx, h.DB, boardTask.AgentTaskID, record.Status)
	if resp.LatestMessage != nil {
		resp.FinalReport = firstNonEmpty(resp.LatestMessage.Content, record.FinalReport)
	} else {
		resp.FinalReport = record.FinalReport
	}
	resp.Artifacts = buildAgentBoardDemoArtifacts(record, metadata, resp.FinalReport)
	resp.Timeline = buildAgentBoardDemoTimeline(record, metadata, resp.FinalReport)
	resp.Task.Lifecycle = buildAgentBoardDemoLifecycle(resp.Timeline, resp.LatestMessage)
	resp.PolicyGates = buildAgentBoardDemoPolicyGates(boardTask, &record, metadata, resp.FinalReport)

	usage, totals, err := loadAgentBoardDemoUsage(ctx, h.DB, boardTask.AgentTaskID)
	if err != nil {
		return resp, err
	}
	resp.Usage = usage
	resp.UsageSummary = totals
	runID, err := h.materializeAgentBoardDemoRunLedger(ctx, boardTask, record, metadata, resp.FinalReport, resp.Artifacts, resp.PolicyGates, totals)
	if err != nil {
		return resp, err
	}
	resp.RunID = runID
	return resp, nil
}

type agentBoardDemoRunTaskRecord struct {
	TaskID        string
	Status        string
	CreatedAt     string
	DispatchedAt  string
	StartedAt     string
	CompletedAt   string
	Error         string
	FailureReason string
	SessionID     string
	WorkDir       string
	FinalReport   string
	IssueID       string
	IssueTitle    string
	IssueStatus   string
	AgentID       string
	AgentName     string
	RuntimeID     string
	RuntimeName   string
	RuntimeStatus string
}

type agentBoardDemoLedgerEvent struct {
	Type       string
	State      string
	Status     string
	Summary    string
	Detail     string
	OccurredAt string
	Metadata   map[string]any
}

func (h *Handler) loadAgentBoardDemoRunTaskRecord(ctx context.Context, taskID string) (agentBoardDemoRunTaskRecord, map[string]string, error) {
	var record agentBoardDemoRunTaskRecord
	var metadataJSON string
	row := h.DB.QueryRow(ctx, `
		SELECT
			atq.id::text,
			atq.status,
			COALESCE(to_char(atq.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.dispatched_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(to_char(atq.completed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			COALESCE(atq.error, ''),
			COALESCE(atq.failure_reason, ''),
			COALESCE(atq.session_id, ''),
			COALESCE(atq.work_dir, ''),
			COALESCE(atq.result::text, ''),
			i.id::text,
			i.title,
			i.status,
			COALESCE(i.metadata::text, '{}'),
			a.id::text,
			a.name,
			ar.id::text,
			ar.name,
			ar.status
		FROM agent_task_queue atq
		JOIN issue i ON i.id = atq.issue_id
		JOIN agent a ON a.id = atq.agent_id
		JOIN agent_runtime ar ON ar.id = atq.runtime_id
		WHERE atq.id = $1
	`, parseUUID(taskID))
	if err := row.Scan(
		&record.TaskID,
		&record.Status,
		&record.CreatedAt,
		&record.DispatchedAt,
		&record.StartedAt,
		&record.CompletedAt,
		&record.Error,
		&record.FailureReason,
		&record.SessionID,
		&record.WorkDir,
		&record.FinalReport,
		&record.IssueID,
		&record.IssueTitle,
		&record.IssueStatus,
		&metadataJSON,
		&record.AgentID,
		&record.AgentName,
		&record.RuntimeID,
		&record.RuntimeName,
		&record.RuntimeStatus,
	); err != nil {
		return record, nil, err
	}
	return record, parseAgentBoardDemoMetadata(metadataJSON), nil
}

func loadAgentBoardDemoLatestTaskMessage(ctx context.Context, pool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, taskID string, taskStatus string) *agentBoardDemoRunMessage {
	rows, err := pool.Query(ctx, `
		SELECT
			COALESCE(type, ''),
			COALESCE(content, ''),
			COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), ''),
			GREATEST(0, EXTRACT(EPOCH FROM (now() - created_at))::bigint)
		FROM task_message
		WHERE task_id = $1 AND COALESCE(content, '') <> ''
		ORDER BY seq DESC
		LIMIT 1
	`, parseUUID(taskID))
	if err != nil {
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		message := agentBoardDemoRunMessage{}
		if err := rows.Scan(&message.Type, &message.Content, &message.Time, &message.AgeSeconds); err == nil {
			message.Stale = agentBoardDemoTaskStatusActive(taskStatus) && message.AgeSeconds >= 15*60
			return &message
		}
	}
	return nil
}

func agentBoardDemoTaskStatusActive(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "failed", "error", "cancelled", "canceled":
		return false
	default:
		return status != ""
	}
}

func loadAgentBoardDemoUsage(ctx context.Context, pool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, taskID string) ([]agentBoardDemoUsage, agentBoardDemoUsageTotals, error) {
	rows, err := pool.Query(ctx, `
		SELECT provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens
		FROM task_usage
		WHERE task_id = $1
		ORDER BY model
	`, parseUUID(taskID))
	if err != nil {
		return nil, agentBoardDemoUsageTotals{}, err
	}
	defer rows.Close()

	usage := make([]agentBoardDemoUsage, 0)
	var totals agentBoardDemoUsageTotals
	for rows.Next() {
		var item agentBoardDemoUsage
		if err := rows.Scan(
			&item.Provider,
			&item.Model,
			&item.InputTokens,
			&item.OutputTokens,
			&item.CacheReadTokens,
			&item.CacheWriteTokens,
		); err != nil {
			return nil, agentBoardDemoUsageTotals{}, err
		}
		usage = append(usage, item)
		totals.InputTokens += item.InputTokens
		totals.OutputTokens += item.OutputTokens
		totals.CacheReadTokens += item.CacheReadTokens
		totals.CacheWriteTokens += item.CacheWriteTokens
	}
	if err := rows.Err(); err != nil {
		return nil, agentBoardDemoUsageTotals{}, err
	}
	totals.TotalTokens = totals.InputTokens + totals.OutputTokens + totals.CacheReadTokens + totals.CacheWriteTokens
	return usage, totals, nil
}

func (h *Handler) materializeAgentBoardDemoRunLedger(
	ctx context.Context,
	boardTask agentBoardDemoTask,
	record agentBoardDemoRunTaskRecord,
	metadata map[string]string,
	finalReport string,
	artifacts []agentBoardDemoArtifact,
	policies []agentBoardDemoPolicy,
	usage agentBoardDemoUsageTotals,
) (string, error) {
	if h.DB == nil || record.TaskID == "" || record.IssueID == "" {
		return "", nil
	}

	workPacket, err := json.Marshal(buildAgentBoardDemoWorkPacket(boardTask, metadata, finalReport, usage))
	if err != nil {
		return "", err
	}

	var runID string
	if err := h.DB.QueryRow(ctx, `
		INSERT INTO agent_run (
			workspace_id, issue_id, task_id, agent_id, runtime_id, title, status,
			source, work_packet, budget_input_tokens, budget_total_tokens,
			started_at, completed_at, updated_at
		)
		SELECT
			i.workspace_id,
			$1::uuid,
			$2::uuid,
			$3::uuid,
			$4::uuid,
			$5,
			$6,
			'workbench',
			$7::jsonb,
			$8,
			$9,
			NULLIF($10, '')::timestamptz,
			NULLIF($11, '')::timestamptz,
			now()
		FROM issue i
		WHERE i.id = $1::uuid
		ON CONFLICT (task_id) DO UPDATE SET
			issue_id = EXCLUDED.issue_id,
			agent_id = EXCLUDED.agent_id,
			runtime_id = EXCLUDED.runtime_id,
			title = EXCLUDED.title,
			status = EXCLUDED.status,
			work_packet = EXCLUDED.work_packet,
			budget_input_tokens = EXCLUDED.budget_input_tokens,
			budget_total_tokens = EXCLUDED.budget_total_tokens,
			started_at = COALESCE(EXCLUDED.started_at, agent_run.started_at),
			completed_at = COALESCE(EXCLUDED.completed_at, agent_run.completed_at),
			updated_at = now()
		RETURNING id::text
	`, record.IssueID, record.TaskID, record.AgentID, record.RuntimeID, boardTask.Title, record.Status, string(workPacket), int64(0), int64(0), record.StartedAt, record.CompletedAt).Scan(&runID); err != nil {
		return "", err
	}

	events := buildAgentBoardDemoLedgerEvents(record, metadata, finalReport, artifacts)
	for seq, event := range events {
		eventMetadata, err := json.Marshal(event.Metadata)
		if err != nil {
			return "", err
		}
		if _, err := h.DB.Exec(ctx, `
			INSERT INTO agent_run_event (
				run_id, seq, event_type, state, status, summary, detail, metadata, occurred_at
			)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8::jsonb, COALESCE(NULLIF($9, '')::timestamptz, now()))
			ON CONFLICT (run_id, event_type) DO UPDATE SET
				seq = LEAST(agent_run_event.seq, EXCLUDED.seq),
				state = EXCLUDED.state,
				status = EXCLUDED.status,
				summary = EXCLUDED.summary,
				detail = EXCLUDED.detail,
				metadata = EXCLUDED.metadata
		`, runID, seq+1, event.Type, event.State, event.Status, event.Summary, event.Detail, string(eventMetadata), event.OccurredAt); err != nil {
			return "", err
		}
	}

	finalArtifacts := append([]agentBoardDemoArtifact{}, artifacts...)
	if finalReport != "" {
		finalArtifacts = append(finalArtifacts, agentBoardDemoArtifact{Type: "final_report", Label: "Final report", Value: finalReport})
	}
	for _, artifact := range finalArtifacts {
		if strings.TrimSpace(artifact.Value) == "" {
			continue
		}
		if _, err := h.DB.Exec(ctx, `
			INSERT INTO agent_run_artifact (run_id, type, label, value, url, metadata, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, '{}'::jsonb, now())
			ON CONFLICT (run_id, type, value) DO UPDATE SET
				label = EXCLUDED.label,
				url = EXCLUDED.url,
				updated_at = now()
		`, runID, artifact.Type, artifact.Label, artifact.Value, artifact.URL); err != nil {
			return "", err
		}
	}

	finalPolicies := append([]agentBoardDemoPolicy{}, policies...)
	finalPolicies = append(finalPolicies, buildAgentBoardDemoBudgetPolicy(usage))
	for _, policy := range finalPolicies {
		if _, err := h.DB.Exec(ctx, `
			INSERT INTO agent_run_policy_decision (
				run_id, policy_id, label, status, detail, applied, enforced, metadata, updated_at
			)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, '{}'::jsonb, now())
			ON CONFLICT (run_id, policy_id) DO UPDATE SET
				label = EXCLUDED.label,
				status = EXCLUDED.status,
				detail = EXCLUDED.detail,
				applied = EXCLUDED.applied,
				enforced = EXCLUDED.enforced,
				updated_at = now()
		`, runID, policy.ID, policy.Label, policy.Status, policy.Detail, policy.Applied, policy.Applied); err != nil {
			return "", err
		}
	}

	return runID, nil
}

func (h *Handler) readAgentBoardDemoRunLedgerDetail(ctx context.Context, runID pgtype.UUID) (agentBoardDemoRunDetailResponse, error) {
	var resp agentBoardDemoRunDetailResponse
	var workspaceID, taskID, runStatus, taskStatus, issueID, issueTitle, issueStatus, agentID, agentName, runtimeID, runtimeName, runtimeStatus string
	var issueNumber int64
	if err := h.DB.QueryRow(ctx, `
		SELECT
			ar.id::text,
			COALESCE(ar.task_id::text, ''),
			ar.status,
			COALESCE(i.id::text, ''),
			COALESCE(i.title, ''),
			COALESCE(i.status, ''),
			COALESCE(i.number, 0),
			COALESCE(i.workspace_id::text, ''),
			COALESCE(atq.status, ''),
			COALESCE(a.id::text, ''),
			COALESCE(a.name, ''),
			COALESCE(rt.id::text, ''),
			COALESCE(rt.name, ''),
			COALESCE(rt.status, '')
		FROM agent_run ar
		LEFT JOIN issue i ON i.id = ar.issue_id
		LEFT JOIN agent_task_queue atq ON atq.id = ar.task_id
		LEFT JOIN agent a ON a.id = ar.agent_id
		LEFT JOIN agent_runtime rt ON rt.id = ar.runtime_id
		WHERE ar.id = $1
	`, runID).Scan(
		&resp.RunID,
		&taskID,
		&runStatus,
		&issueID,
		&issueTitle,
		&issueStatus,
		&issueNumber,
		&workspaceID,
		&taskStatus,
		&agentID,
		&agentName,
		&runtimeID,
		&runtimeName,
		&runtimeStatus,
	); err != nil {
		return resp, err
	}

	boardKey, displayTitle, ok := parseAgentBoardDemoIssueTitle(issueTitle)
	issueKey := ""
	if workspaceID != "" && issueNumber > 0 {
		issueKey = h.getIssuePrefix(ctx, parseUUID(workspaceID)) + "-" + strconv.FormatInt(issueNumber, 10)
	}
	if !ok && workspaceID != "" && issueNumber > 0 {
		boardKey = issueKey
		displayTitle = issueTitle
	}
	taskStatus = firstNonEmpty(taskStatus, runStatus)
	resp.Task = agentBoardDemoTask{
		ID:              firstNonEmpty(boardKey, resp.RunID),
		Key:             boardKey,
		Title:           firstNonEmpty(displayTitle, issueTitle),
		Project:         "demo-repository",
		Status:          taskStatus,
		IssueID:         issueID,
		IssueKey:        issueKey,
		AgentTaskID:     taskID,
		AgentTaskStatus: taskStatus,
		RuntimeID:       runtimeID,
		RuntimeName:     runtimeName,
		Assignees: []agentBoardDemoAssignee{{
			Type:     "agent",
			Name:     firstNonEmpty(agentName, "Codex"),
			Initials: "CX",
			State:    taskStatus,
		}},
	}
	resp.Issue = agentBoardDemoRunIssue{ID: issueID, Key: issueKey, Title: firstNonEmpty(displayTitle, issueTitle), Status: issueStatus}
	resp.Agent = agentBoardDemoRunActor{ID: agentID, Name: agentName}
	resp.Runtime = agentBoardDemoRunActor{ID: runtimeID, Name: runtimeName, Status: runtimeStatus}

	events, failureReason, err := h.loadAgentBoardDemoLedgerEvents(ctx, resp.RunID)
	if err != nil {
		return resp, err
	}
	resp.Timeline = events
	resp.FailureReason = failureReason

	artifacts, finalReport, err := h.loadAgentBoardDemoLedgerArtifacts(ctx, resp.RunID)
	if err != nil {
		return resp, err
	}
	resp.Artifacts = artifacts
	resp.FinalReport = finalReport

	policies, err := h.loadAgentBoardDemoLedgerPolicies(ctx, resp.RunID)
	if err != nil {
		return resp, err
	}
	resp.PolicyGates = policies

	if taskID != "" {
		usage, totals, err := loadAgentBoardDemoUsage(ctx, h.DB, taskID)
		if err != nil {
			return resp, err
		}
		resp.Usage = usage
		resp.UsageSummary = totals
	}
	return resp, nil
}

func (h *Handler) loadAgentBoardDemoLedgerEvents(ctx context.Context, runID string) ([]agentBoardDemoRunEvent, string, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT event_type, state, status, summary, detail,
		       COALESCE(to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
		FROM agent_run_event
		WHERE run_id = $1
		ORDER BY seq, occurred_at, created_at
	`, parseUUID(runID))
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	events := make([]agentBoardDemoRunEvent, 0)
	failureReason := ""
	for rows.Next() {
		var event agentBoardDemoRunEvent
		var summary string
		if err := rows.Scan(&event.ID, &event.State, &event.Status, &summary, &event.Detail, &event.Time); err != nil {
			return nil, "", err
		}
		event.Label = agentBoardDemoEventLabel(event.ID, summary)
		if event.Status == "failed" && failureReason == "" {
			failureReason = event.Detail
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	for i := range events {
		if events[i].Status == "pending" {
			events[i].Current = true
			break
		}
	}
	return events, failureReason, nil
}

func (h *Handler) loadAgentBoardDemoLedgerArtifacts(ctx context.Context, runID string) ([]agentBoardDemoArtifact, string, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT type, label, value, url
		FROM agent_run_artifact
		WHERE run_id = $1
		ORDER BY created_at, type
	`, parseUUID(runID))
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	artifacts := make([]agentBoardDemoArtifact, 0)
	finalReport := ""
	for rows.Next() {
		var artifact agentBoardDemoArtifact
		if err := rows.Scan(&artifact.Type, &artifact.Label, &artifact.Value, &artifact.URL); err != nil {
			return nil, "", err
		}
		if artifact.Type == "final_report" {
			finalReport = artifact.Value
			continue
		}
		artifacts = append(artifacts, artifact)
	}
	return artifacts, finalReport, rows.Err()
}

func (h *Handler) loadAgentBoardDemoLedgerPolicies(ctx context.Context, runID string) ([]agentBoardDemoPolicy, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT policy_id, label, status, detail, applied
		FROM agent_run_policy_decision
		WHERE run_id = $1
		ORDER BY created_at, policy_id
	`, parseUUID(runID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	policies := make([]agentBoardDemoPolicy, 0)
	for rows.Next() {
		var policy agentBoardDemoPolicy
		if err := rows.Scan(&policy.ID, &policy.Label, &policy.Status, &policy.Detail, &policy.Applied); err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, rows.Err()
}

func agentBoardDemoEventLabel(eventType, summary string) string {
	switch eventType {
	case "queued":
		return "Queued"
	case "initializing":
		return "Initializing"
	case "initialized":
		return "Initialized"
	case "claimed":
		return "Claimed"
	case "started":
		return "Started"
	case "repo_action":
		return "Repo action"
	case "file_write":
		return "File write"
	case "validation_passed":
		return "Validation passed"
	case "commit_created":
		return "Commit created"
	case "branch_pushed":
		return "Branch pushed"
	case "pr_opened":
		return "PR opened"
	case "pr_updated":
		return "PR updated"
	case "issue_moved_to_review":
		return "Issue moved to review"
	case "completed":
		return "Completed"
	default:
		return firstNonEmpty(summary, eventType)
	}
}

func buildAgentBoardDemoWorkPacket(boardTask agentBoardDemoTask, metadata map[string]string, finalReport string, usage agentBoardDemoUsageTotals) map[string]any {
	return map[string]any{
		"ticket_intent":       boardTask.Title,
		"repo_binding":        configuredAgentBoardDemoProjectRepoURL(),
		"branch_policy":       "create or reuse a task-scoped branch; no protected-branch pushes without approval",
		"worktree_policy":     "use isolated worktree per run; do not mutate dirty managed checkout directly",
		"allowed_tools":       []string{"codex", "git", "gh", "multica"},
		"forbidden_actions":   []string{"secret edits without approval", "protected branch push without approval", "direct dirty-checkout mutation"},
		"definition_of_done":  []string{"branch or explanation", "validation evidence", "draft PR for code changes", "final report"},
		"validation_commands": []string{firstNonEmpty(agentBoardDemoValidationEvidence(metadata, finalReport), "validation evidence required before completion")},
		"pr_policy":           "draft PR required before moving code-change tasks to review",
		"escalation_rules":    []string{"surface blockers in final report", "keep no-auth local Workbench boundary"},
		"orchestration_stages": map[string]string{
			"agent_initializer": "confirm ticket intent, repo binding, branch/worktree policy, budget, and final-report contract before execution",
			"harness_setup":     "prepare isolated worktree context and record repo/branch/worktree evidence",
			"running_agent":     "restate assignment, perform scoped changes, and collect validation evidence",
			"pr_feedback":       "push branch, open draft PR for code changes, summarize changed files, validation, and reviewer next step",
		},
		"required_final_report": []string{
			"branch", "commit", "PR", "changed files", "validation", "reviewer next step",
		},
		"observed_total_tokens": usage.TotalTokens,
	}
}

func buildAgentBoardDemoBudgetPolicy(usage agentBoardDemoUsageTotals) agentBoardDemoPolicy {
	return agentBoardDemoPolicy{
		ID:      "token_budget",
		Label:   "Token budget",
		Status:  "pass",
		Detail:  "No token cap configured; observed " + strconv.FormatInt(usage.TotalTokens, 10) + " total tokens",
		Applied: true,
	}
}

func buildAgentBoardDemoLedgerEvents(record agentBoardDemoRunTaskRecord, metadata map[string]string, finalReport string, artifacts []agentBoardDemoArtifact) []agentBoardDemoLedgerEvent {
	events := []agentBoardDemoLedgerEvent{{
		Type:       "queued",
		State:      "queued",
		Status:     "complete",
		Summary:    "Task entered the agent queue",
		Detail:     record.TaskID,
		OccurredAt: record.CreatedAt,
	}}
	events = append(events, agentBoardDemoLedgerEvent{
		Type:       "initializing",
		State:      "running",
		Status:     "complete",
		Summary:    "Run initializer prepared policy contract",
		Detail:     "Initializer confirmed repo binding, branch policy, worktree policy, token budget, and final-report contract",
		OccurredAt: firstNonEmpty(record.CreatedAt, record.DispatchedAt, record.StartedAt),
	})
	if record.WorkDir != "" {
		events = append(events, agentBoardDemoLedgerEvent{
			Type:       "initialized",
			State:      "running",
			Status:     "complete",
			Summary:    "Run initializer prepared isolated workspace",
			Detail:     "Initializer created isolated worktree " + record.WorkDir,
			OccurredAt: firstNonEmpty(record.StartedAt, record.DispatchedAt, record.CreatedAt),
		})
	}
	if record.DispatchedAt != "" {
		events = append(events, agentBoardDemoLedgerEvent{Type: "claimed", State: "running", Status: "complete", Summary: "Runtime claimed the task", Detail: record.RuntimeName, OccurredAt: record.DispatchedAt})
	}
	if record.StartedAt != "" {
		events = append(events, agentBoardDemoLedgerEvent{Type: "started", State: "running", Status: "complete", Summary: "Agent execution started", Detail: record.AgentName, OccurredAt: record.StartedAt})
	}
	if record.WorkDir != "" {
		events = append(events, agentBoardDemoLedgerEvent{Type: "repo_action", State: "running", Status: "complete", Summary: "Isolated worktree recorded", Detail: record.WorkDir, OccurredAt: firstNonEmpty(record.StartedAt, record.DispatchedAt, record.CreatedAt)})
	}
	if changed := firstNonEmpty(metadata["changed_files"], metadata["files_changed"]); changed != "" {
		events = append(events, agentBoardDemoLedgerEvent{Type: "file_write", State: "running", Status: "complete", Summary: "Changed files recorded", Detail: changed})
	}
	if commit := firstNonEmpty(metadata["commit"], metadata["commit_sha"], metadata["head_sha"], extractAgentBoardDemoFinalReportValue(finalReport, "Commit")); commit != "" {
		events = append(events, agentBoardDemoLedgerEvent{Type: "commit_created", State: "running", Status: "complete", Summary: "Commit created", Detail: commit})
	}
	if branch := firstNonEmpty(metadata["branch"], metadata["pr_branch"], extractAgentBoardDemoFinalReportValue(finalReport, "Branch")); branch != "" {
		events = append(events, agentBoardDemoLedgerEvent{Type: "branch_pushed", State: "running", Status: "complete", Summary: "Branch pushed", Detail: branch})
	}
	if validation := agentBoardDemoValidationEvidence(metadata, finalReport); validation != "" {
		events = append(events, agentBoardDemoLedgerEvent{Type: "validation_passed", State: "running", Status: "complete", Summary: "Validation evidence recorded", Detail: validation})
	}
	for _, artifact := range artifacts {
		if artifact.Type == "pull_request" {
			eventType := "pr_opened"
			summary := "Draft PR opened"
			if agentBoardDemoPRWasUpdated(metadata, finalReport) {
				eventType = "pr_updated"
				summary = "Draft PR updated"
			}
			events = append(events, agentBoardDemoLedgerEvent{Type: eventType, State: "reviewer", Status: "complete", Summary: summary, Detail: firstNonEmpty(artifact.URL, artifact.Value)})
			break
		}
	}
	if record.IssueStatus == "in_review" || (strings.Contains(strings.ToLower(finalReport), "moved") && strings.Contains(strings.ToLower(finalReport), "in_review")) {
		events = append(events, agentBoardDemoLedgerEvent{Type: "issue_moved_to_review", State: "reviewer", Status: "complete", Summary: "Issue moved to review", Detail: record.IssueID})
	}
	if record.CompletedAt != "" {
		status := "complete"
		if record.Status == "failed" || record.Error != "" || record.FailureReason != "" {
			status = "failed"
		}
		events = append(events, agentBoardDemoLedgerEvent{Type: "completed", State: "done", Status: status, Summary: "Run finished", Detail: firstNonEmpty(record.FailureReason, record.Error, "Run finished"), OccurredAt: record.CompletedAt})
	}
	return events
}

func parseAgentBoardDemoMetadata(raw string) map[string]string {
	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(decoded))
	for key, value := range decoded {
		switch typed := value.(type) {
		case string:
			out[key] = typed
		case float64:
			out[key] = strconv.FormatInt(int64(typed), 10)
		case bool:
			out[key] = strconv.FormatBool(typed)
		}
	}
	return out
}

func extractAgentBoardDemoFinalReportValue(report, label string) string {
	prefix := strings.ToLower(label) + ":"
	for _, line := range strings.Split(report, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), prefix) {
			value := strings.TrimSpace(trimmed[len(label)+1:])
			return strings.Trim(value, "` ")
		}
	}
	return ""
}

func agentBoardDemoPRWasUpdated(metadata map[string]string, finalReport string) bool {
	action := strings.ToLower(strings.TrimSpace(firstNonEmpty(
		metadata["pr_action"],
		metadata["pull_request_action"],
		metadata["pr_status"],
	)))
	switch action {
	case "updated", "update", "reused", "reuse", "existing", "existing_pr":
		return true
	case "opened", "open", "created", "create":
		return false
	}

	report := strings.ToLower(finalReport)
	updateSignals := []string{
		"updated draft pr",
		"updated pr",
		"updated that pr",
		"existing draft pr",
		"existing open pr",
		"already an open draft pr",
		"already has an open pr",
		"rather than creating a duplicate",
	}
	for _, signal := range updateSignals {
		if strings.Contains(report, signal) {
			return true
		}
	}
	return false
}

func buildAgentBoardDemoTimeline(record agentBoardDemoRunTaskRecord, metadata map[string]string, finalReports ...string) []agentBoardDemoRunEvent {
	finalReport := ""
	if len(finalReports) > 0 {
		finalReport = finalReports[0]
	}
	events := []agentBoardDemoRunEvent{
		{ID: "queued", Label: "Queued", State: "queued", Status: "complete", Time: record.CreatedAt, Detail: "Task entered the agent queue"},
	}
	events = append(events, agentBoardDemoRunEvent{
		ID:     "initializing",
		Label:  "Initializing",
		State:  "running",
		Status: "complete",
		Time:   firstNonEmpty(record.CreatedAt, record.DispatchedAt, record.StartedAt),
		Detail: "Initializer confirmed repo binding, branch policy, worktree policy, token budget, and final-report contract",
	})
	if record.WorkDir != "" {
		events = append(events, agentBoardDemoRunEvent{
			ID:     "initialized",
			Label:  "Initialized",
			State:  "running",
			Status: "complete",
			Time:   firstNonEmpty(record.StartedAt, record.DispatchedAt, record.CreatedAt),
			Detail: "Initializer created isolated worktree " + record.WorkDir,
		})
	}
	if record.DispatchedAt != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "claimed", Label: "Claimed", State: "running", Status: "complete", Time: record.DispatchedAt, Detail: "Runtime claimed the queued task"})
	} else if isAgentBoardDemoTerminal(record.Status) || record.StartedAt != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "claimed", Label: "Claimed", State: "running", Status: "complete", Detail: "Runtime claim recorded by task status"})
	} else {
		events = append(events, agentBoardDemoRunEvent{ID: "claimed", Label: "Claimed", State: "waiting", Status: "pending", Detail: "Waiting for a runtime claim"})
	}
	if record.StartedAt != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "started", Label: "Started", State: "running", Status: "complete", Time: record.StartedAt, Detail: "Agent execution started"})
	} else {
		events = append(events, agentBoardDemoRunEvent{ID: "started", Label: "Started", State: "waiting", Status: "pending", Detail: "Waiting for execution start"})
	}
	if record.WorkDir != "" || metadata["branch"] != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "repo_action", Label: "Repo action", State: "running", Status: "complete", Detail: firstNonEmpty(record.WorkDir, metadata["branch"])})
	} else {
		events = append(events, agentBoardDemoRunEvent{ID: "repo_action", Label: "Repo action", State: "waiting", Status: "pending", Detail: "No worktree or branch recorded yet"})
	}
	if changed := firstNonEmpty(metadata["changed_files"], metadata["files_changed"], extractAgentBoardDemoFinalReportValue(finalReport, "Changed files")); changed != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "file_write", Label: "File write", State: "running", Status: "complete", Detail: changed})
	}
	if commit := firstNonEmpty(metadata["commit"], metadata["commit_sha"], metadata["head_sha"], extractAgentBoardDemoFinalReportValue(finalReport, "Commit")); commit != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "commit_created", Label: "Commit created", State: "running", Status: "complete", Detail: commit})
	}
	if branch := firstNonEmpty(metadata["branch"], metadata["pr_branch"], extractAgentBoardDemoFinalReportValue(finalReport, "Branch")); branch != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "branch_pushed", Label: "Branch pushed", State: "running", Status: "complete", Detail: branch})
	}
	if validation := agentBoardDemoValidationEvidence(metadata, finalReport); validation != "" {
		events = append(events, agentBoardDemoRunEvent{ID: "validation_passed", Label: "Validation passed", State: "running", Status: "complete", Detail: validation})
	}
	if metadata["pr_url"] != "" || metadata["pr_number"] != "" {
		eventID := "pr_opened"
		label := "PR opened"
		if agentBoardDemoPRWasUpdated(metadata, finalReport) {
			eventID = "pr_updated"
			label = "PR updated"
		}
		events = append(events, agentBoardDemoRunEvent{ID: eventID, Label: label, State: "reviewer", Status: "complete", Detail: firstNonEmpty(metadata["pr_url"], "#"+metadata["pr_number"])})
	} else {
		events = append(events, agentBoardDemoRunEvent{ID: "pr_opened", Label: "PR opened", State: "waiting", Status: "pending", Detail: "No pull request artifact recorded yet"})
	}
	if record.IssueStatus == "in_review" || (strings.Contains(strings.ToLower(finalReport), "moved") && strings.Contains(strings.ToLower(finalReport), "in_review")) {
		events = append(events, agentBoardDemoRunEvent{ID: "issue_moved_to_review", Label: "Issue moved to review", State: "reviewer", Status: "complete", Detail: record.IssueID})
	}
	if record.CompletedAt != "" {
		state := "done"
		status := "complete"
		label := "Completed"
		detail := "Run finished"
		if record.Status == "failed" || record.Error != "" || record.FailureReason != "" {
			state = "waiting"
			status = "failed"
			label = "Failed"
			detail = firstNonEmpty(record.FailureReason, record.Error, "Run failed")
		}
		events = append(events, agentBoardDemoRunEvent{ID: "completed", Label: label, State: state, Status: status, Time: record.CompletedAt, Detail: detail})
	} else {
		events = append(events, agentBoardDemoRunEvent{ID: "completed", Label: "Completed", State: "waiting", Status: "pending", Detail: "Run is still active"})
	}
	for i := range events {
		if events[i].Status == "pending" {
			events[i].Current = true
			break
		}
	}
	return events
}

func buildAgentBoardDemoLifecycle(events []agentBoardDemoRunEvent, latest *agentBoardDemoRunMessage) *agentBoardDemoLifecycle {
	if len(events) == 0 {
		return nil
	}

	selected := events[len(events)-1]
	for _, event := range events {
		if event.Current {
			selected = event
			break
		}
	}

	lifecycle := &agentBoardDemoLifecycle{
		StageID:    selected.ID,
		StageLabel: selected.Label,
		State:      selected.State,
		Status:     selected.Status,
		Detail:     selected.Detail,
		Time:       selected.Time,
		Current:    selected.Current,
	}
	if latest != nil {
		lifecycle.LatestMessage = latest.Content
		lifecycle.LatestMessageTime = latest.Time
		lifecycle.LatestMessageAgeSeconds = latest.AgeSeconds
		lifecycle.Stale = latest.Stale
	}
	return lifecycle
}

func buildAgentBoardDemoArtifacts(record agentBoardDemoRunTaskRecord, metadata map[string]string, finalReport string) []agentBoardDemoArtifact {
	artifacts := make([]agentBoardDemoArtifact, 0, 6)
	if record.WorkDir != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "worktree", Label: "Worktree", Value: record.WorkDir})
	}
	if branch := firstNonEmpty(metadata["branch"], metadata["pr_branch"], extractAgentBoardDemoFinalReportValue(finalReport, "Branch")); branch != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "branch", Label: "Branch", Value: branch})
	}
	if sha := firstNonEmpty(metadata["commit"], metadata["commit_sha"], metadata["head_sha"], extractAgentBoardDemoFinalReportValue(finalReport, "Commit")); sha != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "commit", Label: "Commit", Value: sha})
	}
	prLabel := "Draft PR"
	if agentBoardDemoPRWasUpdated(metadata, finalReport) {
		prLabel = "Draft PR updated"
	}
	if prURL := firstNonEmpty(metadata["pr_url"], extractAgentBoardDemoFinalReportValue(finalReport, "Draft PR"), extractAgentBoardDemoFinalReportValue(finalReport, "PR")); prURL != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "pull_request", Label: prLabel, Value: firstNonEmpty(metadata["pr_number"], prURL), URL: prURL})
	} else if prNumber := metadata["pr_number"]; prNumber != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "pull_request", Label: prLabel, Value: prNumber})
	}
	if changed := firstNonEmpty(metadata["changed_files"], metadata["files_changed"], extractAgentBoardDemoFinalReportValue(finalReport, "Changed files")); changed != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "changed_files", Label: "Changed files", Value: changed})
	}
	if validation := agentBoardDemoValidationEvidence(metadata, finalReport); validation != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "validation", Label: "Validation", Value: validation})
	}
	if warning := agentBoardDemoExternalCheckWarning(finalReport); warning != "" {
		artifacts = append(artifacts, agentBoardDemoArtifact{Type: "external_checks", Label: "External checks", Value: warning})
	}
	return artifacts
}

func buildAgentBoardDemoPolicyGates(boardTask agentBoardDemoTask, record *agentBoardDemoRunTaskRecord, metadata map[string]string, finalReports ...string) []agentBoardDemoPolicy {
	values := map[string]string{}
	if metadata != nil {
		values = metadata
	}
	worktreeApplied := record != nil && record.WorkDir != ""
	repoApplied := boardTask.AgentTaskID != ""
	initializerApplied := repoApplied && worktreeApplied
	prApplied := values["pr_url"] != "" || values["pr_number"] != ""
	validationEvidence := agentBoardDemoValidationEvidence(values, finalReports...)
	validationApplied := validationEvidence != ""
	policies := []agentBoardDemoPolicy{
		{ID: "initializer_ready", Label: "Run initializer prepared workspace", Status: gateStatus(initializerApplied), Detail: initializerPolicyDetail(record), Applied: initializerApplied},
		{ID: "repo_binding", Label: "Explicit repo binding", Status: gateStatus(repoApplied), Detail: configuredAgentBoardDemoProjectRepoURL(), Applied: repoApplied},
		{ID: "isolated_worktree", Label: "Isolated worktree per run", Status: gateStatus(worktreeApplied), Detail: firstNonEmpty(recordWorkDir(record), "Waiting for runtime worktree report"), Applied: worktreeApplied},
		{ID: "pr_before_review", Label: "PR artifact before review", Status: gateStatus(prApplied), Detail: "Code-change tasks must produce a PR before review", Applied: prApplied},
		{ID: "validation_before_complete", Label: "Validation evidence before complete", Status: gateStatus(validationApplied), Detail: firstNonEmpty(validationEvidence, "Completion should include validation evidence"), Applied: validationApplied},
	}
	if warning := firstNonEmpty(agentBoardDemoExternalCheckWarning(finalReports...), values["external_check_warning"], values["ci_warning"]); warning != "" {
		policies = append(policies, agentBoardDemoPolicy{ID: "external_checks_review", Label: "External checks need review", Status: "warn", Detail: warning, Applied: true})
	}
	return policies
}

func agentBoardDemoValidationEvidence(metadata map[string]string, reports ...string) string {
	if metadata != nil {
		if validation := firstNonEmpty(metadata["validation"], metadata["validation_command"], metadata["validation_status"]); validation != "" {
			return validation
		}
	}
	for _, report := range reports {
		if validation := extractAgentBoardDemoValidationEvidence(report); validation != "" {
			return validation
		}
	}
	return ""
}

func extractAgentBoardDemoValidationEvidence(report string) string {
	for _, line := range strings.Split(report, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "validation:") {
			if idx := strings.Index(trimmed, ":"); idx >= 0 && idx+1 < len(trimmed) {
				return strings.TrimSpace(trimmed[idx+1:])
			}
			return trimmed
		}
		if strings.Contains(lower, "validation") && strings.Contains(lower, "passed") {
			return trimmed
		}
		if strings.Contains(lower, "passed") && (strings.Contains(lower, "proof html") || strings.Contains(lower, "check") || strings.Contains(lower, "ci")) {
			return trimmed
		}
	}
	return ""
}

func agentBoardDemoExternalCheckWarning(reports ...string) string {
	for _, report := range reports {
		for _, line := range strings.Split(report, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			lower := strings.ToLower(trimmed)
			if !strings.Contains(lower, "fail") {
				continue
			}
			if strings.Contains(lower, "workflow") || strings.Contains(lower, "check") || strings.Contains(lower, "ci") || strings.Contains(lower, "action") || strings.Contains(lower, "auto assign") {
				return trimmed
			}
		}
	}
	return ""
}

func recordWorkDir(record *agentBoardDemoRunTaskRecord) string {
	if record == nil {
		return ""
	}
	return record.WorkDir
}

func initializerPolicyDetail(record *agentBoardDemoRunTaskRecord) string {
	if record != nil && record.WorkDir != "" {
		return "Initializer bound repo, prepared isolated worktree " + record.WorkDir + ", and attached policy gates before agent execution"
	}
	return "Waiting for initializer to bind repo, prepare isolated worktree, and attach policy gates"
}

func gateStatus(applied bool) string {
	if applied {
		return "pass"
	}
	return "pending"
}

func isAgentBoardDemoTerminal(status string) bool {
	switch status {
	case "completed", "failed", "cancelled", "canceled", "error":
		return true
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (h *Handler) readAgentBoardDemoRepoHealth(ctx context.Context) agentBoardDemoRepoHealthResponse {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	configuredPath := configuredAgentBoardDemoProjectRepoPath(cwd)
	configuredRemoteURL := configuredAgentBoardDemoProjectRepoURL()
	repoRoot, rootErr := runAgentBoardDemoGit(ctx, configuredPath, "rev-parse", "--show-toplevel")
	if rootErr != nil || repoRoot == "" {
		repoRoot = configuredPath
	}

	resp := agentBoardDemoRepoHealthResponse{
		Repo: agentBoardDemoRepoHealthRepo{
			LocalPath:           repoRoot,
			ConfiguredRemoteURL: configuredRemoteURL,
		},
	}
	checks := make([]agentBoardDemoRepoHealthCheck, 0, 7)

	if stat, err := os.Stat(repoRoot); err == nil && stat.IsDir() {
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "local_directory",
			Label:  "Local directory",
			Status: "pass",
			Detail: repoRoot,
		})
	} else {
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "local_directory",
			Label:  "Local directory",
			Status: "fail",
			Detail: "Backend cannot read the local checkout path",
		})
	}

	if rootErr == nil {
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "git_worktree",
			Label:  "Git worktree",
			Status: "pass",
			Detail: "Git root detected",
		})
	} else {
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "git_worktree",
			Label:  "Git worktree",
			Status: "fail",
			Detail: "Not inside a Git checkout",
		})
	}

	if branch, err := runAgentBoardDemoGit(ctx, repoRoot, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		resp.Repo.Branch = branch
	}
	if headSHA, err := runAgentBoardDemoGit(ctx, repoRoot, "rev-parse", "--short", "HEAD"); err == nil {
		resp.Repo.HeadSHA = headSHA
	}

	remoteURL, remoteErr := runAgentBoardDemoGit(ctx, repoRoot, "remote", "get-url", "origin")
	resp.Repo.RemoteURL = remoteURL
	githubRepo := githubRepoNameFromRemote(remoteURL)
	resp.Repo.GitHubRepo = githubRepo
	switch {
	case remoteErr != nil || remoteURL == "":
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "github_remote",
			Label:  "GitHub remote",
			Status: "warn",
			Detail: "origin remote is not configured",
		})
	case githubRepo == "":
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "github_remote",
			Label:  "GitHub remote",
			Status: "warn",
			Detail: "origin is configured but is not a GitHub repo",
		})
	default:
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "github_remote",
			Label:  "GitHub remote",
			Status: "pass",
			Detail: githubRepo,
		})
	}

	if configuredRemoteURL != "" {
		if normalizedGitRemote(remoteURL) == normalizedGitRemote(configuredRemoteURL) {
			checks = append(checks, agentBoardDemoRepoHealthCheck{
				ID:     "repo_binding",
				Label:  "Repo binding",
				Status: "pass",
				Detail: "Matches configured project repo",
			})
		} else {
			checks = append(checks, agentBoardDemoRepoHealthCheck{
				ID:     "repo_binding",
				Label:  "Repo binding",
				Status: "fail",
				Detail: "origin does not match configured project repo",
			})
		}
	}

	if status, err := runAgentBoardDemoGit(ctx, repoRoot, "status", "--porcelain"); err != nil {
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "working_tree",
			Label:  "Working tree",
			Status: "warn",
			Detail: "Git status unavailable",
		})
	} else if status == "" {
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "working_tree",
			Label:  "Working tree",
			Status: "pass",
			Detail: "Clean working tree",
		})
	} else {
		resp.Repo.Dirty = true
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "working_tree",
			Label:  "Working tree",
			Status: "warn",
			Detail: "Local changes are present",
		})
	}

	runtime, err := h.readAgentBoardDemoLocalRuntime(ctx)
	switch {
	case err != nil:
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "codex_runtime",
			Label:  "Codex runtime",
			Status: "warn",
			Detail: "Runtime status unavailable",
		})
	case runtime.Codex.Available:
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "codex_runtime",
			Label:  "Codex runtime",
			Status: "pass",
			Detail: runtime.Codex.Name,
		})
	default:
		checks = append(checks, agentBoardDemoRepoHealthCheck{
			ID:     "codex_runtime",
			Label:  "Codex runtime",
			Status: "warn",
			Detail: "No online local Codex runtime",
		})
	}

	resp.Checks = checks
	resp.Summary = summarizeAgentBoardDemoRepoHealth(checks)
	return resp
}

func configuredAgentBoardDemoProjectRepoPath(cwd string) string {
	if path := strings.TrimSpace(os.Getenv("WORKBENCH_PROJECT_REPO_PATH")); path != "" {
		return path
	}
	if stat, err := os.Stat(defaultAgentBoardDemoProjectRepoPath); err == nil && stat.IsDir() {
		return defaultAgentBoardDemoProjectRepoPath
	}
	return cwd
}

func configuredAgentBoardDemoProjectRepoURL() string {
	if url := strings.TrimSpace(os.Getenv("WORKBENCH_PROJECT_REPO_URL")); url != "" {
		return url
	}
	return defaultAgentBoardDemoProjectRepoURL
}

func (h *Handler) dispatchAgentBoardDemoCodexTask(ctx context.Context, input agentBoardDemoDispatchRequest) (agentBoardDemoDispatchResponse, error) {
	if h.DB == nil || h.Queries == nil || h.TxStarter == nil || h.TaskService == nil {
		return agentBoardDemoDispatchResponse{}, errors.New("dispatch dependencies unavailable")
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = "Workbench local Codex validation " + time.Now().UTC().Format("20060102-150405")
	}

	var target struct {
		RuntimeID   string
		WorkspaceID string
		AgentID     string
		AgentName   string
		RuntimeName string
		OwnerID     string
	}
	if err := h.DB.QueryRow(ctx, `
		SELECT
			ar.id::text,
			ar.workspace_id::text,
			COALESCE(a.id::text, ''),
			COALESCE(a.name, ''),
			ar.name,
			COALESCE(a.owner_id::text, ar.owner_id::text, owner_member.user_id::text, '')
		FROM agent_runtime ar
		LEFT JOIN LATERAL (
			SELECT id, name, owner_id, created_at
			FROM agent
			WHERE runtime_id = ar.id AND archived_at IS NULL
			ORDER BY created_at ASC
			LIMIT 1
		) a ON true
		LEFT JOIN LATERAL (
			SELECT user_id
			FROM member
			WHERE workspace_id = ar.workspace_id
			ORDER BY CASE WHEN role = 'owner' THEN 0 ELSE 1 END, created_at ASC
			LIMIT 1
		) owner_member ON true
		WHERE ar.provider = 'codex' AND ar.status = 'online'
		ORDER BY ar.last_seen_at DESC NULLS LAST, ar.created_at DESC
		LIMIT 1
	`).Scan(
		&target.RuntimeID,
		&target.WorkspaceID,
		&target.AgentID,
		&target.AgentName,
		&target.RuntimeName,
		&target.OwnerID,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return agentBoardDemoDispatchResponse{}, errAgentBoardDemoCodexRuntimeUnavailable
		}
		return agentBoardDemoDispatchResponse{}, err
	}
	if target.OwnerID == "" {
		return agentBoardDemoDispatchResponse{}, errors.New("Codex runtime workspace has no owner/member for issue creation")
	}

	wsUUID := parseUUID(target.WorkspaceID)
	ownerUUID := parseUUID(target.OwnerID)
	var agentUUID pgtype.UUID
	if target.AgentID != "" {
		agentUUID = parseUUID(target.AgentID)
	}

	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return agentBoardDemoDispatchResponse{}, err
	}
	defer tx.Rollback(ctx)

	qtx := h.Queries.WithTx(tx)
	if target.AgentID == "" {
		agentName := "Codex Workbench"
		if len(target.RuntimeID) >= 8 {
			agentName += " " + target.RuntimeID[:8]
		}
		agent, err := qtx.CreateAgent(ctx, db.CreateAgentParams{
			WorkspaceID:        wsUUID,
			Name:               agentName,
			Description:        "Local Workbench Codex runner",
			AvatarUrl:          pgtype.Text{},
			RuntimeMode:        "local",
			RuntimeConfig:      []byte("{}"),
			RuntimeID:          parseUUID(target.RuntimeID),
			Visibility:         "workspace",
			MaxConcurrentTasks: 1,
			OwnerID:            ownerUUID,
			Instructions:       "Handle local Workbench tickets using the managed project repository and report branch, PR, validation, and token usage evidence.",
			CustomEnv:          []byte("{}"),
			CustomArgs:         []byte("[]"),
			McpConfig:          nil,
			Model:              pgtype.Text{},
			ThinkingLevel:      pgtype.Text{},
		})
		if err != nil {
			return agentBoardDemoDispatchResponse{}, err
		}
		target.AgentID = uuidToString(agent.ID)
		target.AgentName = agent.Name
		agentUUID = agent.ID
	}

	issueNumber, err := qtx.IncrementIssueCounter(ctx, wsUUID)
	if err != nil {
		return agentBoardDemoDispatchResponse{}, err
	}
	position, err := issueposition.NextTopPosition(ctx, tx, wsUUID, "todo")
	if err != nil {
		return agentBoardDemoDispatchResponse{}, err
	}
	projectID, err := ensureAgentBoardDemoProjectResource(ctx, tx, qtx, wsUUID, ownerUUID)
	if err != nil {
		return agentBoardDemoDispatchResponse{}, err
	}

	description := strings.TrimSpace(input.Description)
	if description == "" {
		description = "Local workbench validation task. Confirm the local Codex runtime can claim this issue and leave a short status update. Do not modify files unless explicitly asked."
	}
	issue, err := qtx.CreateIssue(ctx, db.CreateIssueParams{
		WorkspaceID:   wsUUID,
		Title:         title,
		Description:   pgtype.Text{String: description, Valid: true},
		Status:        "todo",
		Priority:      "low",
		AssigneeType:  pgtype.Text{String: "agent", Valid: true},
		AssigneeID:    agentUUID,
		CreatorType:   "member",
		CreatorID:     ownerUUID,
		ParentIssueID: pgtype.UUID{},
		Position:      position,
		StartDate:     pgtype.Timestamptz{},
		DueDate:       pgtype.Timestamptz{},
		Number:        issueNumber,
		ProjectID:     projectID,
	})
	if err != nil {
		return agentBoardDemoDispatchResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return agentBoardDemoDispatchResponse{}, err
	}

	task, err := h.TaskService.EnqueueTaskForIssue(ctx, issue)
	if err != nil {
		return agentBoardDemoDispatchResponse{}, err
	}

	prefix := h.getIssuePrefix(ctx, issue.WorkspaceID)
	resp := agentBoardDemoDispatchResponse{
		IssueID:    uuidToString(issue.ID),
		IssueKey:   prefix + "-" + strconv.Itoa(int(issue.Number)),
		TaskID:     uuidToString(task.ID),
		TaskStatus: task.Status,
		AgentID:    target.AgentID,
		AgentName:  target.AgentName,
		RuntimeID:  target.RuntimeID,
		Runtime:    target.RuntimeName,
	}
	if record, metadata, err := h.loadAgentBoardDemoRunTaskRecord(ctx, resp.TaskID); err == nil {
		boardTask := agentBoardDemoTask{
			Key:             resp.IssueKey,
			Title:           title,
			IssueID:         resp.IssueID,
			IssueKey:        resp.IssueKey,
			AgentTaskID:     resp.TaskID,
			AgentTaskStatus: resp.TaskStatus,
			RuntimeID:       resp.RuntimeID,
			RuntimeName:     resp.Runtime,
		}
		if _, err := h.materializeAgentBoardDemoRunLedger(ctx, boardTask, record, metadata, "", nil, buildAgentBoardDemoPolicyGates(boardTask, &record, metadata), agentBoardDemoUsageTotals{}); err != nil {
			slog.Warn("workbench initial run ledger materialization failed", "task_id", resp.TaskID, "error", err)
		}
	} else {
		slog.Warn("workbench initial run ledger record load failed", "task_id", resp.TaskID, "error", err)
	}
	return agentBoardDemoDispatchResponse{
		IssueID:    resp.IssueID,
		IssueKey:   resp.IssueKey,
		TaskID:     resp.TaskID,
		TaskStatus: resp.TaskStatus,
		AgentID:    resp.AgentID,
		AgentName:  resp.AgentName,
		RuntimeID:  resp.RuntimeID,
		Runtime:    resp.Runtime,
	}, nil
}

func ensureAgentBoardDemoProjectResource(ctx context.Context, tx pgx.Tx, qtx *db.Queries, workspaceID, ownerID pgtype.UUID) (pgtype.UUID, error) {
	var projectID pgtype.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		FROM project
		WHERE workspace_id = $1 AND title = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, workspaceID, agentBoardDemoProjectTitle).Scan(&projectID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, err
		}
		project, createErr := qtx.CreateProject(ctx, db.CreateProjectParams{
			WorkspaceID: workspaceID,
			Title:       agentBoardDemoProjectTitle,
			Description: pgtype.Text{String: "Local Workbench project used to bind Codex smoke tickets to the demo repository.", Valid: true},
			Icon:        pgtype.Text{},
			Status:      "in_progress",
			LeadType:    pgtype.Text{},
			LeadID:      pgtype.UUID{},
			Priority:    "medium",
		})
		if createErr != nil {
			return pgtype.UUID{}, createErr
		}
		projectID = project.ID
	}

	repoURL := configuredAgentBoardDemoProjectRepoURL()
	resourceRef, err := json.Marshal(map[string]string{"url": repoURL})
	if err != nil {
		return pgtype.UUID{}, err
	}
	var existingResourceID pgtype.UUID
	err = tx.QueryRow(ctx, `
		SELECT id
		FROM project_resource
		WHERE project_id = $1
		  AND workspace_id = $2
		  AND resource_type = 'github_repo'
		  AND resource_ref = $3::jsonb
		LIMIT 1
	`, projectID, workspaceID, resourceRef).Scan(&existingResourceID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, err
		}
		if _, createErr := qtx.CreateProjectResource(ctx, db.CreateProjectResourceParams{
			ProjectID:    projectID,
			WorkspaceID:  workspaceID,
			ResourceType: "github_repo",
			ResourceRef:  resourceRef,
			Label:        pgtype.Text{String: "Workbench demo repository", Valid: true},
			Position:     0,
			CreatedBy:    ownerID,
		}); createErr != nil {
			return pgtype.UUID{}, createErr
		}
	}
	return projectID, nil
}

func runAgentBoardDemoGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmdArgs := append([]string{"-C", dir}, args...)
	out, err := exec.CommandContext(ctx, "git", cmdArgs...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func githubRepoNameFromRemote(remoteURL string) string {
	remoteURL = normalizedGitRemote(remoteURL)
	if remoteURL == "" {
		return ""
	}
	if strings.Count(remoteURL, "/") == 1 && !strings.Contains(remoteURL, ":") {
		return remoteURL
	}
	if strings.HasPrefix(remoteURL, "git@github.com:") {
		return strings.TrimPrefix(remoteURL, "git@github.com:")
	}
	for _, prefix := range []string{"https://github.com/", "http://github.com/", "ssh://git@github.com/"} {
		if strings.HasPrefix(remoteURL, prefix) {
			return strings.TrimPrefix(remoteURL, prefix)
		}
	}
	return ""
}

func normalizedGitRemote(remoteURL string) string {
	remoteURL = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(remoteURL, "#"), ".git"))
	if strings.HasPrefix(remoteURL, "https://github.com/") {
		return strings.TrimPrefix(remoteURL, "https://github.com/")
	}
	if strings.HasPrefix(remoteURL, "http://github.com/") {
		return strings.TrimPrefix(remoteURL, "http://github.com/")
	}
	if strings.HasPrefix(remoteURL, "git@github.com:") {
		return strings.TrimPrefix(remoteURL, "git@github.com:")
	}
	if strings.HasPrefix(remoteURL, "ssh://git@github.com/") {
		return strings.TrimPrefix(remoteURL, "ssh://git@github.com/")
	}
	return remoteURL
}

func summarizeAgentBoardDemoRepoHealth(checks []agentBoardDemoRepoHealthCheck) agentBoardDemoRepoHealthSummary {
	summary := agentBoardDemoRepoHealthSummary{
		Ready:  true,
		Status: "ready",
		Total:  len(checks),
	}
	for _, check := range checks {
		switch check.Status {
		case "pass":
			summary.Passed++
		case "warn":
			summary.Warnings++
		case "fail":
			summary.Failed++
		}
	}
	if summary.Failed > 0 {
		summary.Ready = false
		summary.Status = "blocked"
	} else if summary.Warnings > 0 {
		summary.Status = "warning"
	}
	return summary
}

func agentBoardDemoApprovalIDFromPath(path, suffix string) string {
	const prefix = "/api/demo/agent-board/approvals/"
	return strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
}

func agentBoardDemoTaskIDFromPath(path, suffix string) string {
	const prefix = "/api/demo/agent-board/tasks/"
	return strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
}

func parseAgentBoardDemoIssueTitle(title string) (string, string, bool) {
	title = strings.TrimSpace(title)
	if !strings.HasPrefix(title, "[MUL-") {
		return "", "", false
	}
	end := strings.Index(title, "]")
	if end <= 1 {
		return "", "", false
	}
	key := strings.TrimSpace(title[1:end])
	if _, err := strconv.Atoi(strings.TrimPrefix(key, "MUL-")); err != nil {
		return "", "", false
	}
	taskTitle := strings.TrimSpace(title[end+1:])
	if taskTitle == "" {
		taskTitle = key
	}
	return key, taskTitle, true
}

func agentBoardDemoTaskIDForKey(key string) string {
	number := strings.TrimPrefix(strings.TrimSpace(key), "MUL-")
	if number == "" {
		return ""
	}
	return "task-" + number
}

func agentBoardDemoColumnForRun(issueStatus, taskStatus string) string {
	switch taskStatus {
	case "completed":
		if issueStatus == "done" || issueStatus == "closed" {
			return "done"
		}
		return "review"
	case "queued", "pending":
		return "assigned"
	case "failed", "error":
		return "running"
	default:
		return "running"
	}
}

func agentBoardDemoPriorityLabel(priority string) string {
	switch strings.ToLower(strings.TrimSpace(priority)) {
	case "urgent":
		return "Urgent"
	case "high":
		return "High"
	case "low":
		return "Low"
	default:
		return "Medium"
	}
}

func newAgentBoardDemoStore() *agentBoardDemoStoreState {
	snapshot := buildAgentBoardDemoResponse()
	return &agentBoardDemoStoreState{
		snapshot:           snapshot,
		nextNumber:         nextAgentBoardDemoTaskNumber(snapshot),
		nextActivityNumber: 1,
	}
}

func resetAgentBoardDemoStoreForTest() {
	agentBoardDemoStore = newAgentBoardDemoStore()
}

func (s *agentBoardDemoStoreState) Snapshot() agentBoardDemoResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	return cloneAgentBoardDemoResponse(s.snapshot)
}

func (s *agentBoardDemoStoreState) nextActivityID(kind string) string {
	number := s.nextActivityNumber
	s.nextActivityNumber++
	return "activity-" + strconv.Itoa(number) + "-" + kind
}

func (s *agentBoardDemoStoreState) FindTask(taskID string) (agentBoardDemoTask, bool) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return agentBoardDemoTask{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, column := range s.snapshot.Columns {
		for _, task := range column.Tasks {
			if task.ID == taskID {
				return task, true
			}
		}
	}
	return agentBoardDemoTask{}, false
}

func (s *agentBoardDemoStoreState) CreateTask(input agentBoardDemoCreateTaskRequest) (agentBoardDemoResponse, bool) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return agentBoardDemoResponse{}, false
	}
	project := strings.TrimSpace(input.Project)
	if project == "" {
		project = "Workbench"
	}
	priority := strings.TrimSpace(input.Priority)
	if priority == "" {
		priority = "Medium"
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	number := s.nextNumber
	s.nextNumber++
	key := "MUL-" + strconv.Itoa(number)
	task := agentBoardDemoTask{
		ID:             "task-" + strconv.Itoa(number),
		Key:            key,
		Title:          title,
		Project:        project,
		Priority:       priority,
		Status:         "ready",
		ReviewRequired: false,
		Assignees:      []agentBoardDemoAssignee{agentBoardDemoAssigneeForName(input.Assignee)},
	}

	for i, column := range s.snapshot.Columns {
		if column.ID == "ready" {
			s.snapshot.Columns[i].Tasks = append(s.snapshot.Columns[i].Tasks, task)
			break
		}
	}
	s.snapshot.Summary.WIPCurrent++
	s.snapshot.Activity = append([]agentBoardDemoActivity{{
		ID:      s.nextActivityID("created-" + strconv.Itoa(number)),
		Agent:   "You",
		TaskKey: key,
		Summary: "Created " + key + ": " + title,
		State:   "queued",
		Time:    "Just now",
	}}, s.snapshot.Activity...)

	return cloneAgentBoardDemoResponse(s.snapshot), true
}

func (s *agentBoardDemoStoreState) MarkTaskStarted(taskID string, dispatch agentBoardDemoDispatchResponse) (agentBoardDemoResponse, bool) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return agentBoardDemoResponse{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var movingTask agentBoardDemoTask
	sourceColumnIndex := -1
	runningColumnIndex := -1
	for i, column := range s.snapshot.Columns {
		if column.ID == "running" {
			runningColumnIndex = i
		}
		for _, task := range column.Tasks {
			if task.ID == taskID {
				movingTask = task
				sourceColumnIndex = i
			}
		}
	}
	if movingTask.ID == "" || sourceColumnIndex == -1 || runningColumnIndex == -1 {
		return agentBoardDemoResponse{}, false
	}

	sourceTasks := s.snapshot.Columns[sourceColumnIndex].Tasks
	remainingTasks := make([]agentBoardDemoTask, 0, len(sourceTasks))
	for _, task := range sourceTasks {
		if task.ID != taskID {
			remainingTasks = append(remainingTasks, task)
		}
	}
	s.snapshot.Columns[sourceColumnIndex].Tasks = remainingTasks

	movingTask.Status = "running"
	movingTask.IssueID = dispatch.IssueID
	movingTask.IssueKey = dispatch.IssueKey
	movingTask.AgentTaskID = dispatch.TaskID
	movingTask.AgentTaskStatus = dispatch.TaskStatus
	movingTask.RuntimeID = dispatch.RuntimeID
	movingTask.RuntimeName = dispatch.Runtime
	movingTask.Lifecycle = &agentBoardDemoLifecycle{
		StageID:    "claimed",
		StageLabel: "Claimed",
		State:      "running",
		Status:     "pending",
		Detail:     "Runtime claim is being recorded",
		Current:    true,
	}
	for i := range movingTask.Assignees {
		if movingTask.Assignees[i].Type == "agent" {
			movingTask.Assignees[i].State = dispatch.TaskStatus
		}
	}

	s.snapshot.Columns[runningColumnIndex].Tasks = append(s.snapshot.Columns[runningColumnIndex].Tasks, movingTask)
	s.snapshot.Activity = append([]agentBoardDemoActivity{{
		ID:      s.nextActivityID("started-" + taskID),
		Agent:   dispatch.AgentName,
		TaskKey: movingTask.Key,
		Summary: "Started Codex for " + movingTask.Key + " as " + dispatch.IssueKey + " (" + dispatch.TaskStatus + ")",
		State:   "running",
		Time:    "Just now",
	}}, s.snapshot.Activity...)

	return cloneAgentBoardDemoResponse(s.snapshot), true
}

func (s *agentBoardDemoStoreState) UpdateTaskRuntimeStatuses(statuses map[string]agentBoardDemoTaskRuntimeStatus) {
	if len(statuses) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for columnIndex := range s.snapshot.Columns {
		for taskIndex := range s.snapshot.Columns[columnIndex].Tasks {
			task := &s.snapshot.Columns[columnIndex].Tasks[taskIndex]
			if task.AgentTaskID == "" {
				continue
			}
			status, ok := statuses[task.AgentTaskID]
			if !ok || status.Status == "" || task.AgentTaskStatus == status.Status {
				continue
			}

			task.AgentTaskStatus = status.Status
			for assigneeIndex := range task.Assignees {
				if task.Assignees[assigneeIndex].Type == "agent" {
					task.Assignees[assigneeIndex].State = status.Status
				}
			}
			if status.Status == "failed" || status.Status == "error" {
				task.BlockedReason = firstNonEmptyString(status.FailureReason, status.Error, "Codex task failed")
				task.Lifecycle = &agentBoardDemoLifecycle{
					StageID:    "completed",
					StageLabel: "Failed",
					State:      "waiting",
					Status:     "failed",
					Detail:     task.BlockedReason,
					Current:    true,
				}
				s.snapshot.Summary.Blocked++
			} else if status.Status == "completed" {
				task.Lifecycle = &agentBoardDemoLifecycle{
					StageID:    "completed",
					StageLabel: "Completed",
					State:      "done",
					Status:     "complete",
					Detail:     "Codex task completed",
					Current:    true,
				}
			}

			if status.Status == "completed" || status.Status == "failed" || status.Status == "error" {
				s.snapshot.Activity = append([]agentBoardDemoActivity{{
					ID:      s.nextActivityID("runtime-status-" + task.ID + "-" + status.Status),
					Agent:   "Codex",
					TaskKey: task.Key,
					Summary: "Codex task " + status.Status + " for " + task.Key,
					State:   agentBoardDemoActivityStateForRuntimeStatus(status.Status),
					Time:    "Just now",
				}}, s.snapshot.Activity...)
			}
		}
	}
}

func (s *agentBoardDemoStoreState) UpsertDurableTasks(tasks []agentBoardDemoTask) {
	if len(tasks) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, task := range tasks {
		if task.ID == "" || task.Key == "" || task.AgentTaskID == "" {
			continue
		}
		inserted := false
		for columnIndex := range s.snapshot.Columns {
			filtered := s.snapshot.Columns[columnIndex].Tasks[:0]
			for _, existing := range s.snapshot.Columns[columnIndex].Tasks {
				if existing.ID == task.ID || existing.AgentTaskID == task.AgentTaskID {
					continue
				}
				filtered = append(filtered, existing)
			}
			s.snapshot.Columns[columnIndex].Tasks = filtered
			if s.snapshot.Columns[columnIndex].ID == task.Status {
				s.snapshot.Columns[columnIndex].Tasks = append(s.snapshot.Columns[columnIndex].Tasks, task)
				inserted = true
			}
		}
		if !inserted {
			for columnIndex := range s.snapshot.Columns {
				if s.snapshot.Columns[columnIndex].ID == "running" {
					task.Status = "running"
					s.snapshot.Columns[columnIndex].Tasks = append(s.snapshot.Columns[columnIndex].Tasks, task)
					break
				}
			}
		}
		if number, err := strconv.Atoi(strings.TrimPrefix(task.Key, "MUL-")); err == nil && number >= s.nextNumber {
			s.nextNumber = number + 1
		}
	}
	s.recomputeSummaryLocked()
}

func (s *agentBoardDemoStoreState) recomputeSummaryLocked() {
	s.snapshot.Summary.WIPCurrent = 0
	s.snapshot.Summary.Blocked = 0
	s.snapshot.Summary.ReviewWaiting = 0
	for _, column := range s.snapshot.Columns {
		for _, task := range column.Tasks {
			if column.ID != "done" {
				s.snapshot.Summary.WIPCurrent++
			}
			if task.BlockedReason != "" || task.AgentTaskStatus == "failed" || task.AgentTaskStatus == "error" {
				s.snapshot.Summary.Blocked++
			}
			if column.ID == "review" {
				s.snapshot.Summary.ReviewWaiting++
			}
		}
	}
}

func (s *agentBoardDemoStoreState) MoveTask(taskID, targetColumnID string) (agentBoardDemoResponse, bool) {
	targetColumnID = strings.TrimSpace(targetColumnID)
	if taskID == "" || targetColumnID == "" {
		return agentBoardDemoResponse{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var movingTask agentBoardDemoTask
	sourceColumnIndex := -1
	targetColumnIndex := -1
	targetColumnLabel := ""

	for i, column := range s.snapshot.Columns {
		if column.ID == targetColumnID {
			targetColumnIndex = i
			targetColumnLabel = column.Label
		}
		for _, task := range column.Tasks {
			if task.ID == taskID {
				movingTask = task
				sourceColumnIndex = i
			}
		}
	}
	if movingTask.ID == "" || sourceColumnIndex == -1 || targetColumnIndex == -1 {
		return agentBoardDemoResponse{}, false
	}
	if sourceColumnIndex == targetColumnIndex {
		return cloneAgentBoardDemoResponse(s.snapshot), true
	}

	sourceTasks := s.snapshot.Columns[sourceColumnIndex].Tasks
	remainingTasks := make([]agentBoardDemoTask, 0, len(sourceTasks)-1)
	for _, task := range sourceTasks {
		if task.ID != taskID {
			remainingTasks = append(remainingTasks, task)
		}
	}
	s.snapshot.Columns[sourceColumnIndex].Tasks = remainingTasks

	movingTask.Status = targetColumnID
	if targetColumnID == "review" {
		movingTask.ReviewRequired = true
	}
	if targetColumnID == "done" {
		movingTask.ReviewRequired = false
	}
	s.snapshot.Columns[targetColumnIndex].Tasks = append(s.snapshot.Columns[targetColumnIndex].Tasks, movingTask)
	state := "running"
	if targetColumnID == "done" {
		state = "done"
	}
	s.snapshot.Activity = append([]agentBoardDemoActivity{{
		ID:      s.nextActivityID("moved-" + taskID + "-" + targetColumnID),
		Agent:   "You",
		TaskKey: movingTask.Key,
		Summary: "Moved " + movingTask.Key + " to " + targetColumnLabel,
		State:   state,
		Time:    "Just now",
	}}, s.snapshot.Activity...)
	s.recomputeSummaryLocked()

	return cloneAgentBoardDemoResponse(s.snapshot), true
}

func (s *agentBoardDemoStoreState) ArchiveTask(taskID string) (agentBoardDemoResponse, bool) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return agentBoardDemoResponse{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var archivedTask agentBoardDemoTask
	sourceColumnIndex := -1
	for i, column := range s.snapshot.Columns {
		for _, task := range column.Tasks {
			if task.ID == taskID {
				archivedTask = task
				sourceColumnIndex = i
				break
			}
		}
		if archivedTask.ID != "" {
			break
		}
	}
	if archivedTask.ID == "" || sourceColumnIndex == -1 {
		return agentBoardDemoResponse{}, false
	}

	sourceTasks := s.snapshot.Columns[sourceColumnIndex].Tasks
	filtered := make([]agentBoardDemoTask, 0, len(sourceTasks)-1)
	for _, task := range sourceTasks {
		if task.ID != taskID {
			filtered = append(filtered, task)
		}
	}
	s.snapshot.Columns[sourceColumnIndex].Tasks = filtered
	s.snapshot.Activity = append([]agentBoardDemoActivity{{
		ID:      s.nextActivityID("archived-" + taskID),
		Agent:   "You",
		TaskKey: archivedTask.Key,
		Summary: "Archived " + archivedTask.Key + " from the active board",
		State:   "done",
		Time:    "Just now",
	}}, s.snapshot.Activity...)
	s.recomputeSummaryLocked()

	return cloneAgentBoardDemoResponse(s.snapshot), true
}

func (s *agentBoardDemoStoreState) ClearLocalDoneTasks() (agentBoardDemoResponse, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cleared := 0
	for columnIndex := range s.snapshot.Columns {
		if s.snapshot.Columns[columnIndex].ID != "done" {
			continue
		}
		filtered := s.snapshot.Columns[columnIndex].Tasks[:0]
		for _, task := range s.snapshot.Columns[columnIndex].Tasks {
			if task.IssueID == "" && task.AgentTaskID == "" {
				cleared++
				continue
			}
			filtered = append(filtered, task)
		}
		s.snapshot.Columns[columnIndex].Tasks = filtered
		break
	}
	if cleared > 0 {
		label := "tickets"
		if cleared == 1 {
			label = "ticket"
		}
		s.snapshot.Activity = append([]agentBoardDemoActivity{{
			ID:      s.nextActivityID("cleared-local-done"),
			Agent:   "You",
			TaskKey: "Done",
			Summary: "Cleared " + strconv.Itoa(cleared) + " local Done " + label,
			State:   "done",
			Time:    "Just now",
		}}, s.snapshot.Activity...)
	}
	s.recomputeSummaryLocked()

	return cloneAgentBoardDemoResponse(s.snapshot), cleared
}

func (s *agentBoardDemoStoreState) ClearLocalSmokeTasks() (agentBoardDemoResponse, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cleared := 0
	for columnIndex := range s.snapshot.Columns {
		filtered := s.snapshot.Columns[columnIndex].Tasks[:0]
		for _, task := range s.snapshot.Columns[columnIndex].Tasks {
			if isAgentBoardDemoLocalSmokeTask(task) {
				cleared++
				continue
			}
			filtered = append(filtered, task)
		}
		s.snapshot.Columns[columnIndex].Tasks = filtered
	}
	if cleared > 0 {
		label := "tickets"
		if cleared == 1 {
			label = "ticket"
		}
		s.snapshot.Activity = append([]agentBoardDemoActivity{{
			ID:      s.nextActivityID("cleared-local-smoke"),
			Agent:   "You",
			TaskKey: "Smoke",
			Summary: "Cleared " + strconv.Itoa(cleared) + " local smoke " + label,
			State:   "done",
			Time:    "Just now",
		}}, s.snapshot.Activity...)
	}
	s.recomputeSummaryLocked()

	return cloneAgentBoardDemoResponse(s.snapshot), cleared
}

func isAgentBoardDemoLocalSmokeTask(task agentBoardDemoTask) bool {
	if task.IssueID != "" || task.AgentTaskID != "" {
		return false
	}
	title := strings.ToLower(strings.TrimSpace(task.Title))
	return strings.HasPrefix(title, "smoke test ticket")
}

func (s *agentBoardDemoStoreState) MutateApproval(approvalID, action string) (agentBoardDemoResponse, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	resp := s.snapshot
	var target agentBoardDemoApproval
	approvals := make([]agentBoardDemoApproval, 0, len(resp.Approvals))
	for _, approval := range resp.Approvals {
		if approval.ID == approvalID {
			target = approval
			continue
		}
		approvals = append(approvals, approval)
	}
	if target.ID == "" {
		return agentBoardDemoResponse{}, false
	}

	resp.Approvals = approvals
	if resp.Summary.ReviewWaiting > 0 {
		resp.Summary.ReviewWaiting--
	}

	switch action {
	case "approve":
		resp.Activity = append([]agentBoardDemoActivity{{
			ID:      s.nextActivityID("approved-" + target.ID),
			Agent:   "You",
			TaskKey: target.TaskKey,
			Summary: "Human gate approved: " + target.Title,
			State:   "done",
			Time:    "Just now",
		}}, resp.Activity...)
	case "request_changes":
		resp.Summary.Blocked++
		resp.Activity = append([]agentBoardDemoActivity{{
			ID:      s.nextActivityID("request-changes-" + target.ID),
			Agent:   "You",
			TaskKey: target.TaskKey,
			Summary: "Human gate changes requested: " + target.Title,
			State:   "waiting",
			Time:    "Just now",
		}}, resp.Activity...)
	}

	s.snapshot = resp
	return cloneAgentBoardDemoResponse(s.snapshot), true
}

func nextAgentBoardDemoTaskNumber(resp agentBoardDemoResponse) int {
	maxNumber := 4100
	for _, column := range resp.Columns {
		for _, task := range column.Tasks {
			number, err := strconv.Atoi(strings.TrimPrefix(task.Key, "MUL-"))
			if err == nil && number > maxNumber {
				maxNumber = number
			}
		}
	}
	return maxNumber + 1
}

func agentBoardDemoAssigneeForName(name string) agentBoardDemoAssignee {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Codex"
	}
	if name == "You" {
		return agentBoardDemoAssignee{Type: "human", Name: name, Initials: "Y", State: "available"}
	}
	initials := map[string]string{
		"Claude": "CL",
		"Codex":  "CX",
		"Gemini": "GM",
		"Kiro":   "KI",
	}
	if initials[name] == "" {
		initials[name] = strings.ToUpper(name[:min(len(name), 2)])
	}
	return agentBoardDemoAssignee{Type: "agent", Name: name, Initials: initials[name], State: "queued"}
}

func agentBoardDemoActivityStateForRuntimeStatus(status string) string {
	switch status {
	case "completed":
		return "done"
	case "failed", "error":
		return "waiting"
	default:
		return "running"
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func cloneAgentBoardDemoResponse(resp agentBoardDemoResponse) agentBoardDemoResponse {
	clone := resp
	clone.Columns = make([]agentBoardDemoColumn, len(resp.Columns))
	for i, column := range resp.Columns {
		clone.Columns[i] = column
		clone.Columns[i].Tasks = make([]agentBoardDemoTask, len(column.Tasks))
		for j, task := range column.Tasks {
			clone.Columns[i].Tasks[j] = task
			clone.Columns[i].Tasks[j].Assignees = make([]agentBoardDemoAssignee, len(task.Assignees))
			copy(clone.Columns[i].Tasks[j].Assignees, task.Assignees)
			if task.Lifecycle != nil {
				lifecycle := *task.Lifecycle
				clone.Columns[i].Tasks[j].Lifecycle = &lifecycle
			}
		}
	}
	clone.Activity = make([]agentBoardDemoActivity, len(resp.Activity))
	copy(clone.Activity, resp.Activity)
	clone.Approvals = make([]agentBoardDemoApproval, len(resp.Approvals))
	copy(clone.Approvals, resp.Approvals)
	return clone
}

func buildAgentBoardDemoResponse() agentBoardDemoResponse {
	return agentBoardDemoResponse{
		Workspace: agentBoardDemoWorkspace{
			Name: "Atlas Project",
			Slug: "workbench",
		},
		Summary: agentBoardDemoSummary{
			ActiveAgents:  3,
			WIPCurrent:    0,
			WIPLimit:      10,
			Blocked:       0,
			ReviewWaiting: 0,
		},
		Columns: []agentBoardDemoColumn{
			{
				ID:    "ready",
				Label: "Ready",
				Tasks: []agentBoardDemoTask{},
			},
			{
				ID:    "assigned",
				Label: "Assigned",
				Tasks: []agentBoardDemoTask{},
			},
			{
				ID:    "running",
				Label: "Running",
				Tasks: []agentBoardDemoTask{},
			},
			{
				ID:    "review",
				Label: "Review",
				Tasks: []agentBoardDemoTask{},
			},
			{
				ID:    "done",
				Label: "Done",
				Tasks: []agentBoardDemoTask{},
			},
		},
		Activity:  []agentBoardDemoActivity{},
		Approvals: []agentBoardDemoApproval{},
	}
}
