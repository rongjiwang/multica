package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func resetAgentBoardDemoTestState(t *testing.T) {
	t.Helper()
	resetAgentBoardDemoStoreForTest()
	agentBoardDemoHydrateDurableRuns = false
	t.Cleanup(func() {
		agentBoardDemoHydrateDurableRuns = true
	})
}

func enableAgentBoardDemoDurableHydrationForTest(t *testing.T) {
	t.Helper()
	agentBoardDemoHydrateDurableRuns = true
}

func seedAgentBoardDemoApprovalForTest(t *testing.T, approval agentBoardDemoApproval) {
	t.Helper()
	agentBoardDemoStore.mu.Lock()
	defer agentBoardDemoStore.mu.Unlock()
	agentBoardDemoStore.snapshot.Approvals = []agentBoardDemoApproval{approval}
	agentBoardDemoStore.snapshot.Summary.ReviewWaiting = 1
}

func TestGetAgentBoardDemo(t *testing.T) {
	resetAgentBoardDemoTestState(t)

	req := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	w := httptest.NewRecorder()

	testHandler.GetAgentBoardDemo(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemo: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Workspace struct {
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"workspace"`
		Summary struct {
			ActiveAgents  int `json:"active_agents"`
			WIPCurrent    int `json:"wip_current"`
			WIPLimit      int `json:"wip_limit"`
			Blocked       int `json:"blocked"`
			ReviewWaiting int `json:"review_waiting"`
		} `json:"summary"`
		Columns []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
			Tasks []struct {
				Key       string `json:"key"`
				Title     string `json:"title"`
				Assignees []struct {
					Type  string `json:"type"`
					Name  string `json:"name"`
					State string `json:"state"`
				} `json:"assignees"`
			} `json:"tasks"`
		} `json:"columns"`
		Activity []struct {
			Agent   string `json:"agent"`
			State   string `json:"state"`
			TaskKey string `json:"task_key"`
		} `json:"activity"`
		Approvals []struct {
			Title   string `json:"title"`
			TaskKey string `json:"task_key"`
		} `json:"approvals"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if resp.Workspace.Slug != "workbench" {
		t.Fatalf("workspace.slug: want workbench, got %q", resp.Workspace.Slug)
	}
	if resp.Summary.ActiveAgents < 1 {
		t.Fatalf("active_agents: want at least one active agent, got %d", resp.Summary.ActiveAgents)
	}
	if len(resp.Columns) != 5 {
		t.Fatalf("columns: want 5 workflow columns, got %d", len(resp.Columns))
	}
	if resp.Columns[0].ID != "ready" || resp.Columns[2].ID != "running" {
		t.Fatalf("columns should be workflow-state ordered, got first=%q third=%q", resp.Columns[0].ID, resp.Columns[2].ID)
	}
	for _, column := range resp.Columns {
		if len(column.Tasks) != 0 {
			t.Fatalf("seed board should not include unrelated task data, column=%q tasks=%+v", column.ID, column.Tasks)
		}
	}
	if len(resp.Activity) != 0 {
		t.Fatalf("seed board should not include unrelated activity, got %+v", resp.Activity)
	}
	if len(resp.Approvals) != 0 {
		t.Fatalf("seed board should not include unrelated human gates, got %+v", resp.Approvals)
	}
	if resp.Summary.WIPCurrent != 0 || resp.Summary.Blocked != 0 || resp.Summary.ReviewWaiting != 0 {
		t.Fatalf("seed summary should start empty, got %+v", resp.Summary)
	}
}

func TestApproveAgentBoardDemoApproval(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	seedAgentBoardDemoApprovalForTest(t, agentBoardDemoApproval{
		ID:          "approval-1",
		Title:       "Review generated migration for route safety",
		TaskKey:     "MUL-4103",
		RequestedBy: "Codex",
		Reason:      "Touches backend routes",
	})

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/approvals/approval-1/approve", nil)
	w := httptest.NewRecorder()

	testHandler.ApproveAgentBoardDemoApproval(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("ApproveAgentBoardDemoApproval: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp agentBoardDemoResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if resp.Summary.ReviewWaiting != 0 {
		t.Fatalf("review_waiting: want 0 after approval, got %d", resp.Summary.ReviewWaiting)
	}
	for _, approval := range resp.Approvals {
		if approval.ID == "approval-1" {
			t.Fatal("approved gate should be removed from approvals")
		}
	}
	if len(resp.Activity) == 0 || resp.Activity[0].State != "done" || !strings.Contains(resp.Activity[0].Summary, "approved") {
		t.Fatalf("first activity should record approval, got %+v", resp.Activity)
	}
}

func TestAgentBoardDemoApprovalMutationsSerializeEmptyApprovalsAsArray(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	seedAgentBoardDemoApprovalForTest(t, agentBoardDemoApproval{
		ID:          "approval-1",
		Title:       "Review generated migration for route safety",
		TaskKey:     "MUL-4103",
		RequestedBy: "Codex",
		Reason:      "Touches backend routes",
	})

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/approvals/approval-1/approve", nil)
	w := httptest.NewRecorder()

	testHandler.ApproveAgentBoardDemoApproval(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("ApproveAgentBoardDemoApproval: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	approvals, ok := raw["approvals"].([]any)
	if !ok {
		t.Fatalf("empty approvals should serialize as [], got %T in %s", raw["approvals"], w.Body.String())
	}
	if len(approvals) != 0 {
		t.Fatalf("empty approvals should have length 0, got %d in %s", len(approvals), w.Body.String())
	}
}

func TestRequestChangesAgentBoardDemoApproval(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	seedAgentBoardDemoApprovalForTest(t, agentBoardDemoApproval{
		ID:          "approval-2",
		Title:       "Approve visual density before expanding board",
		TaskKey:     "MUL-4102",
		RequestedBy: "Codex",
		Reason:      "Locks first-screen workflow hierarchy",
	})

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/approvals/approval-2/request-changes", nil)
	w := httptest.NewRecorder()

	testHandler.RequestChangesAgentBoardDemoApproval(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("RequestChangesAgentBoardDemoApproval: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp agentBoardDemoResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if resp.Summary.Blocked != 1 {
		t.Fatalf("blocked: want 1 after request changes, got %d", resp.Summary.Blocked)
	}
	if len(resp.Activity) == 0 || resp.Activity[0].State != "waiting" || !strings.Contains(resp.Activity[0].Summary, "changes requested") {
		t.Fatalf("first activity should record requested changes, got %+v", resp.Activity)
	}
}

func TestCreateAgentBoardDemoTaskPersistsForLaterReads(t *testing.T) {
	resetAgentBoardDemoTestState(t)

	body := bytes.NewBufferString(`{"title":"Investigate flaky local runtime","project":"Runtime","priority":"High","assignee":"Codex"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", body)
	w := httptest.NewRecorder()

	testHandler.CreateAgentBoardDemoTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var created agentBoardDemoResponse
	if err := json.NewDecoder(w.Body).Decode(&created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.Summary.WIPCurrent != 1 {
		t.Fatalf("wip_current: want 1 after create, got %d", created.Summary.WIPCurrent)
	}
	if len(created.Columns[0].Tasks) == 0 {
		t.Fatal("ready column should contain the created task")
	}
	newTask := created.Columns[0].Tasks[len(created.Columns[0].Tasks)-1]
	if newTask.Title != "Investigate flaky local runtime" || newTask.Project != "Runtime" || newTask.Assignees[0].Name != "Codex" {
		t.Fatalf("created task mismatch: %+v", newTask)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	getW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(getW, getReq)
	var reread agentBoardDemoResponse
	if err := json.NewDecoder(getW.Body).Decode(&reread); err != nil {
		t.Fatalf("decode reread response: %v", err)
	}
	found := false
	for _, task := range reread.Columns[0].Tasks {
		if task.ID == newTask.ID && task.Title == newTask.Title {
			found = true
		}
	}
	if !found {
		t.Fatalf("created task %q should persist for later reads: %+v", newTask.ID, reread.Columns[0].Tasks)
	}
}

func TestMoveAgentBoardDemoTaskPersistsForLaterReads(t *testing.T) {
	resetAgentBoardDemoTestState(t)

	createBody := bytes.NewBufferString(`{"title":"Move me into review","project":"demo-repository","priority":"High","assignee":"Codex"}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", createBody)
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}

	body := bytes.NewBufferString(`{"column_id":"review"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-4101/move", body)
	w := httptest.NewRecorder()

	testHandler.MoveAgentBoardDemoTask(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("MoveAgentBoardDemoTask: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	getW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(getW, getReq)

	var resp agentBoardDemoResponse
	if err := json.NewDecoder(getW.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	for _, task := range resp.Columns[0].Tasks {
		if task.ID == "task-4101" {
			t.Fatal("moved task should no longer be in ready column")
		}
	}
	reviewColumn := resp.Columns[3]
	found := false
	for _, task := range reviewColumn.Tasks {
		if task.ID == "task-4101" {
			found = true
			if task.Status != "review" || !task.ReviewRequired {
				t.Fatalf("moved task should update status and review flag, got %+v", task)
			}
		}
	}
	if !found {
		t.Fatalf("moved task should be in review column: %+v", reviewColumn.Tasks)
	}
	if len(resp.Activity) == 0 || resp.Activity[0].TaskKey != "MUL-4101" || !strings.Contains(resp.Activity[0].Summary, "Moved MUL-4101 to Review") {
		t.Fatalf("move should prepend activity entry, got %+v", resp.Activity)
	}
}

func TestAgentBoardDemoRepeatedMovesUseUniqueActivityIDs(t *testing.T) {
	resetAgentBoardDemoTestState(t)

	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", bytes.NewBufferString(`{"title":"Move me repeatedly","project":"demo-repository","priority":"High","assignee":"Codex"}`))
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}

	for _, columnID := range []string{"review", "assigned", "review"} {
		req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-4101/move", bytes.NewBufferString(`{"column_id":"`+columnID+`"}`))
		w := httptest.NewRecorder()
		testHandler.MoveAgentBoardDemoTask(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("MoveAgentBoardDemoTask(%s): expected 200, got %d: %s", columnID, w.Code, w.Body.String())
		}
	}

	resp := agentBoardDemoStore.Snapshot()
	if duplicateID := firstDuplicateAgentBoardDemoActivityID(resp.Activity); duplicateID != "" {
		t.Fatalf("activity ids should be unique, duplicate=%q activity=%+v", duplicateID, resp.Activity)
	}
}

func TestMoveAgentBoardDemoTaskToDonePersistsDurableIssueStatus(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	agentBoardDemoStore.mu.Lock()
	agentBoardDemoStore.nextNumber = 9911
	agentBoardDemoStore.mu.Unlock()
	const daemonID = "workbench-done-persist-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (done persist test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	var agentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, description, runtime_mode, runtime_config,
			runtime_id, visibility, max_concurrent_tasks, owner_id,
			instructions, custom_env, custom_args
		)
		VALUES ($1, 'Codex Done Persist Test', '', 'local', '{}'::jsonb, $2, 'workspace', 1, $3, '', '{}'::jsonb, '[]'::jsonb)
		RETURNING id
	`, testWorkspaceID, runtimeID, testUserID).Scan(&agentID); err != nil {
		t.Fatalf("insert codex agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title LIKE '[MUL-9911]%'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE id = $1`, agentID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", bytes.NewBufferString(`{"title":"Persist done review","project":"demo-repository","priority":"High","assignee":"Codex"}`))
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}
	startReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-9911/start-codex", nil)
	startW := httptest.NewRecorder()
	testHandler.StartAgentBoardDemoTask(startW, startReq)
	if startW.Code != http.StatusCreated {
		t.Fatalf("StartAgentBoardDemoTask: expected 201, got %d: %s", startW.Code, startW.Body.String())
	}
	var startResp agentBoardDemoStartTaskResponse
	if err := json.NewDecoder(startW.Body).Decode(&startResp); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if _, err := testPool.Exec(ctx, `UPDATE issue SET status = 'in_review' WHERE id = $1`, startResp.Dispatch.IssueID); err != nil {
		t.Fatalf("prepare review issue: %v", err)
	}
	if _, err := testPool.Exec(ctx, `UPDATE agent_task_queue SET status = 'completed', completed_at = now() WHERE id = $1`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("prepare completed review run: %v", err)
	}

	resetAgentBoardDemoTestState(t)
	enableAgentBoardDemoDurableHydrationForTest(t)
	getReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	getW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(getW, getReq)
	if getW.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemo: expected 200, got %d: %s", getW.Code, getW.Body.String())
	}
	moveReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-9911/move", bytes.NewBufferString(`{"column_id":"done"}`))
	moveW := httptest.NewRecorder()
	testHandler.MoveAgentBoardDemoTask(moveW, moveReq)
	if moveW.Code != http.StatusOK {
		t.Fatalf("MoveAgentBoardDemoTask: expected 200, got %d: %s", moveW.Code, moveW.Body.String())
	}
	var issueStatus string
	if err := testPool.QueryRow(ctx, `SELECT status FROM issue WHERE id = $1`, startResp.Dispatch.IssueID).Scan(&issueStatus); err != nil {
		t.Fatalf("read issue status: %v", err)
	}
	if issueStatus != "done" {
		t.Fatalf("moving a durable review task to Done should persist issue.status=done, got %q", issueStatus)
	}

	resetAgentBoardDemoTestState(t)
	enableAgentBoardDemoDurableHydrationForTest(t)
	rereadReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	rereadW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(rereadW, rereadReq)
	if rereadW.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemo reread: expected 200, got %d: %s", rereadW.Code, rereadW.Body.String())
	}
	var reread agentBoardDemoResponse
	if err := json.NewDecoder(rereadW.Body).Decode(&reread); err != nil {
		t.Fatalf("decode reread: %v", err)
	}
	if task := findAgentBoardDemoTaskInColumn(reread, "review", "task-9911"); task.ID != "" {
		t.Fatalf("done durable task should not rehydrate into review: %+v", task)
	}
	if task := findAgentBoardDemoTaskInColumn(reread, "done", "task-9911"); task.ID == "" || task.Status != "done" || task.ReviewRequired {
		t.Fatalf("done durable task should rehydrate in done without review gate: %+v", task)
	}
}

func TestArchiveAgentBoardDemoTaskHidesDurableTaskButKeepsRunDetail(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	agentBoardDemoStore.mu.Lock()
	agentBoardDemoStore.nextNumber = 9912
	agentBoardDemoStore.mu.Unlock()
	const daemonID = "workbench-archive-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (archive test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	var agentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, description, runtime_mode, runtime_config,
			runtime_id, visibility, max_concurrent_tasks, owner_id,
			instructions, custom_env, custom_args
		)
		VALUES ($1, 'Codex Archive Test', '', 'local', '{}'::jsonb, $2, 'workspace', 1, $3, '', '{}'::jsonb, '[]'::jsonb)
		RETURNING id
	`, testWorkspaceID, runtimeID, testUserID).Scan(&agentID); err != nil {
		t.Fatalf("insert codex agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_run_event WHERE run_id IN (SELECT id FROM agent_task_run WHERE task_id IN (SELECT id FROM agent_task_queue WHERE runtime_id = $1))`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_run_policy_decision WHERE run_id IN (SELECT id FROM agent_task_run WHERE task_id IN (SELECT id FROM agent_task_queue WHERE runtime_id = $1))`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_run WHERE task_id IN (SELECT id FROM agent_task_queue WHERE runtime_id = $1)`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title LIKE '[MUL-9912]%'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE id = $1`, agentID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", bytes.NewBufferString(`{"title":"Archive completed review","project":"demo-repository","priority":"High","assignee":"Codex"}`))
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}
	startReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-9912/start-codex", nil)
	startW := httptest.NewRecorder()
	testHandler.StartAgentBoardDemoTask(startW, startReq)
	if startW.Code != http.StatusCreated {
		t.Fatalf("StartAgentBoardDemoTask: expected 201, got %d: %s", startW.Code, startW.Body.String())
	}
	var startResp agentBoardDemoStartTaskResponse
	if err := json.NewDecoder(startW.Body).Decode(&startResp); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		UPDATE issue
		SET status = 'in_review',
		    metadata = jsonb_build_object(
				'branch', 'codex/archive-test',
				'pr_url', 'https://github.com/GTLAW-PlatOps/demo-repository/pull/99'
			)
		WHERE id = $1
	`, startResp.Dispatch.IssueID); err != nil {
		t.Fatalf("prepare review issue: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		UPDATE agent_task_queue
		SET status = 'completed',
		    dispatched_at = COALESCE(dispatched_at, created_at + interval '1 second'),
		    started_at = COALESCE(started_at, created_at + interval '2 seconds'),
		    completed_at = created_at + interval '3 seconds',
		    work_dir = '/tmp/multica-worktrees/archive-test',
		    result = '"Archived after review"'::jsonb
		WHERE id = $1
	`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("prepare completed task: %v", err)
	}

	resetAgentBoardDemoTestState(t)
	enableAgentBoardDemoDurableHydrationForTest(t)
	getReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	getW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(getW, getReq)
	if getW.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemo: expected 200, got %d: %s", getW.Code, getW.Body.String())
	}
	var board agentBoardDemoResponse
	if err := json.NewDecoder(getW.Body).Decode(&board); err != nil {
		t.Fatalf("decode board: %v", err)
	}
	if task := findAgentBoardDemoTaskInColumn(board, "review", "task-9912"); task.ID == "" {
		t.Fatalf("durable completed task should be visible in review before archive: %+v", board.Columns[3].Tasks)
	}

	archiveReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-9912/archive", nil)
	archiveW := httptest.NewRecorder()
	testHandler.ArchiveAgentBoardDemoTask(archiveW, archiveReq)
	if archiveW.Code != http.StatusOK {
		t.Fatalf("ArchiveAgentBoardDemoTask: expected 200, got %d: %s", archiveW.Code, archiveW.Body.String())
	}
	var issueStatus string
	if err := testPool.QueryRow(ctx, `SELECT status FROM issue WHERE id = $1`, startResp.Dispatch.IssueID).Scan(&issueStatus); err != nil {
		t.Fatalf("read issue status: %v", err)
	}
	if issueStatus != "cancelled" {
		t.Fatalf("archive should persist issue.status=cancelled, got %q", issueStatus)
	}

	resetAgentBoardDemoTestState(t)
	enableAgentBoardDemoDurableHydrationForTest(t)
	rereadReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	rereadW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(rereadW, rereadReq)
	if rereadW.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemo reread: expected 200, got %d: %s", rereadW.Code, rereadW.Body.String())
	}
	var reread agentBoardDemoResponse
	if err := json.NewDecoder(rereadW.Body).Decode(&reread); err != nil {
		t.Fatalf("decode reread: %v", err)
	}
	for _, column := range reread.Columns {
		if task := findAgentBoardDemoTaskInColumn(reread, column.ID, "task-9912"); task.ID != "" {
			t.Fatalf("archived durable task should be hidden from default board, found in %s: %+v", column.ID, task)
		}
	}

	runReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board/tasks/task-9912/run", nil)
	runW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemoTaskRun(runW, runReq)
	if runW.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemoTaskRun after archive: expected 200, got %d: %s", runW.Code, runW.Body.String())
	}
	var runDetail agentBoardDemoRunDetailResponse
	if err := json.NewDecoder(runW.Body).Decode(&runDetail); err != nil {
		t.Fatalf("decode run detail: %v", err)
	}
	if runDetail.RunID == "" || runDetail.Task.AgentTaskID != startResp.Dispatch.TaskID {
		t.Fatalf("archived run detail should remain durable, got run_id=%q task=%+v", runDetail.RunID, runDetail.Task)
	}
	if runDetail.Issue.Status != "cancelled" {
		t.Fatalf("archived run detail should expose cancelled issue status, got %+v", runDetail.Issue)
	}
}

func TestClearAgentBoardDemoLocalDoneTasksKeepsDurableRuns(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	agentBoardDemoStore.mu.Lock()
	agentBoardDemoStore.snapshot.Columns[4].Tasks = []agentBoardDemoTask{
		{
			ID:             "task-local-smoke",
			Key:            "MUL-4998",
			Title:          "Smoke test ticket",
			Project:        "Workbench",
			Priority:       "Medium",
			Status:         "done",
			ReviewRequired: true,
			Assignees:      []agentBoardDemoAssignee{agentBoardDemoAssigneeForName("Codex")},
		},
		{
			ID:              "task-durable-run",
			Key:             "MUL-4999",
			Title:           "Durable completed run",
			Project:         "Workbench",
			Priority:        "Low",
			Status:          "done",
			IssueID:         "issue-4999",
			AgentTaskID:     "queue-4999",
			AgentTaskStatus: "completed",
			ReviewRequired:  false,
			Assignees:       []agentBoardDemoAssignee{agentBoardDemoAssigneeForName("Codex")},
		},
	}
	agentBoardDemoStore.recomputeSummaryLocked()
	agentBoardDemoStore.mu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/local-done/clear", nil)
	w := httptest.NewRecorder()
	testHandler.ClearAgentBoardDemoLocalDoneTasks(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ClearAgentBoardDemoLocalDoneTasks: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp agentBoardDemoResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if task := findAgentBoardDemoTaskInColumn(resp, "done", "task-local-smoke"); task.ID != "" {
		t.Fatalf("local smoke task should be cleared from done: %+v", task)
	}
	if task := findAgentBoardDemoTaskInColumn(resp, "done", "task-durable-run"); task.ID == "" {
		t.Fatalf("durable run should stay in done: %+v", resp.Columns[4].Tasks)
	}
	if len(resp.Activity) == 0 || !strings.Contains(resp.Activity[0].Summary, "Cleared 1 local Done ticket") {
		t.Fatalf("clear should record activity, got %+v", resp.Activity)
	}
}

func TestClearAgentBoardDemoLocalSmokeTasksKeepsDurableRuns(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	agentBoardDemoStore.mu.Lock()
	agentBoardDemoStore.snapshot.Columns[2].Tasks = []agentBoardDemoTask{
		{
			ID:             "task-local-running-smoke",
			Key:            "MUL-4997",
			Title:          "Smoke test ticket 1781155593708",
			Project:        "Workbench",
			Priority:       "Low",
			Status:         "running",
			ReviewRequired: false,
			Assignees:      []agentBoardDemoAssignee{agentBoardDemoAssigneeForName("Codex")},
		},
	}
	agentBoardDemoStore.snapshot.Columns[3].Tasks = []agentBoardDemoTask{
		{
			ID:             "task-local-review-smoke",
			Key:            "MUL-4998",
			Title:          "Smoke test ticket 1781140095018",
			Project:        "Workbench",
			Priority:       "Medium",
			Status:         "review",
			ReviewRequired: true,
			Assignees:      []agentBoardDemoAssignee{agentBoardDemoAssigneeForName("Codex")},
		},
		{
			ID:              "task-durable-smoke",
			Key:             "MUL-4999",
			Title:           "Smoke test ticket 1781155653344",
			Project:         "Workbench",
			Priority:        "Low",
			Status:          "review",
			IssueID:         "issue-4999",
			AgentTaskID:     "queue-4999",
			AgentTaskStatus: "running",
			ReviewRequired:  false,
			Assignees:       []agentBoardDemoAssignee{agentBoardDemoAssigneeForName("Codex")},
		},
	}
	agentBoardDemoStore.recomputeSummaryLocked()
	agentBoardDemoStore.mu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/local-smoke/clear", nil)
	w := httptest.NewRecorder()
	testHandler.ClearAgentBoardDemoLocalSmokeTasks(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ClearAgentBoardDemoLocalSmokeTasks: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp agentBoardDemoResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if task := findAgentBoardDemoTaskInColumn(resp, "running", "task-local-running-smoke"); task.ID != "" {
		t.Fatalf("local running smoke task should be cleared: %+v", task)
	}
	if task := findAgentBoardDemoTaskInColumn(resp, "review", "task-local-review-smoke"); task.ID != "" {
		t.Fatalf("local review smoke task should be cleared: %+v", task)
	}
	if task := findAgentBoardDemoTaskInColumn(resp, "review", "task-durable-smoke"); task.ID == "" {
		t.Fatalf("durable smoke task should stay visible: %+v", resp.Columns[3].Tasks)
	}
	if len(resp.Activity) == 0 || !strings.Contains(resp.Activity[0].Summary, "Cleared 2 local smoke tickets") {
		t.Fatalf("clear should record activity, got %+v", resp.Activity)
	}
}

func TestGetAgentBoardDemoLocalRuntimeReportsOnlineCodexRuntime(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	const daemonID = "workbench-test-daemon"
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE daemon_id = $1`, daemonID)
	})
	if _, err := testPool.Exec(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at
		)
		VALUES ($1, $2, 'Codex (local test)', 'local', 'codex', 'online', '{}', '{}', now())
	`, testWorkspaceID, daemonID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board/local-runtime", nil)
	w := httptest.NewRecorder()

	testHandler.GetAgentBoardDemoLocalRuntime(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemoLocalRuntime: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Codex struct {
			Available bool   `json:"available"`
			Provider  string `json:"provider"`
			Status    string `json:"status"`
			Name      string `json:"name"`
			DaemonID  string `json:"daemon_id"`
		} `json:"codex"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.Codex.Available || resp.Codex.Provider != "codex" || resp.Codex.Status != "online" {
		t.Fatalf("codex runtime readiness mismatch: %+v", resp.Codex)
	}
	if resp.Codex.Name != "Codex (local test)" || resp.Codex.DaemonID != daemonID {
		t.Fatalf("codex runtime identity mismatch: %+v", resp.Codex)
	}
}

func TestGetAgentBoardDemoRepoHealthReportsLocalGitAndRuntimeReadiness(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	repoRoot, err := runAgentBoardDemoGit(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatalf("resolve test git root: %v", err)
	}
	remoteURL, err := runAgentBoardDemoGit(ctx, repoRoot, "remote", "get-url", "origin")
	if err != nil {
		t.Fatalf("resolve test git remote: %v", err)
	}
	t.Setenv("WORKBENCH_PROJECT_REPO_PATH", repoRoot)
	t.Setenv("WORKBENCH_PROJECT_REPO_URL", remoteURL)

	const daemonID = "workbench-repo-health-test-daemon"
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE daemon_id = $1`, daemonID)
	})
	if _, err := testPool.Exec(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at
		)
		VALUES ($1, $2, 'Codex (repo health test)', 'local', 'codex', 'online', '{}', '{}', now())
	`, testWorkspaceID, daemonID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board/repo-health", nil)
	w := httptest.NewRecorder()

	testHandler.GetAgentBoardDemoRepoHealth(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemoRepoHealth: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp agentBoardDemoRepoHealthResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Repo.LocalPath == "" {
		t.Fatalf("repo health should include local path: %+v", resp.Repo)
	}
	if resp.Summary.Total != len(resp.Checks) || len(resp.Checks) < 5 {
		t.Fatalf("repo health summary/check mismatch: summary=%+v checks=%+v", resp.Summary, resp.Checks)
	}
	for _, id := range []string{"local_directory", "git_worktree", "github_remote", "repo_binding", "working_tree", "codex_runtime"} {
		check := findAgentBoardDemoRepoHealthCheck(resp.Checks, id)
		if check.ID == "" {
			t.Fatalf("repo health should include %q check: %+v", id, resp.Checks)
		}
		if check.Status == "" || check.Detail == "" {
			t.Fatalf("repo health check %q should include status and detail: %+v", id, check)
		}
	}
	if got := findAgentBoardDemoRepoHealthCheck(resp.Checks, "codex_runtime"); got.Status != "pass" {
		t.Fatalf("codex runtime check should pass with inserted runtime: %+v", got)
	}
	if got := findAgentBoardDemoRepoHealthCheck(resp.Checks, "git_worktree"); got.Status != "pass" {
		t.Fatalf("git worktree check should pass inside repository: %+v", got)
	}
	if got := findAgentBoardDemoRepoHealthCheck(resp.Checks, "repo_binding"); got.Status != "pass" {
		t.Fatalf("repo binding check should pass when origin matches configured repo: %+v", got)
	}
}

func TestDispatchAgentBoardDemoCodexTaskCreatesRealIssueAndQueueRow(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	const daemonID = "workbench-dispatch-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (dispatch test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	var agentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, description, runtime_mode, runtime_config,
			runtime_id, visibility, max_concurrent_tasks, owner_id,
			instructions, custom_env, custom_args
		)
		VALUES ($1, 'Codex Dispatch Test', '', 'local', '{}'::jsonb, $2, 'workspace', 1, $3, '', '{}'::jsonb, '[]'::jsonb)
		RETURNING id
	`, testWorkspaceID, runtimeID, testUserID).Scan(&agentID); err != nil {
		t.Fatalf("insert codex agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title LIKE 'Workbench local Codex validation%'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE id = $1`, agentID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/dispatch-codex", bytes.NewBufferString(`{"title":"Workbench local Codex validation test"}`))
	w := httptest.NewRecorder()

	testHandler.DispatchAgentBoardDemoCodexTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("DispatchAgentBoardDemoCodexTask: expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		IssueID    string `json:"issue_id"`
		IssueKey   string `json:"issue_key"`
		TaskID     string `json:"task_id"`
		TaskStatus string `json:"task_status"`
		AgentID    string `json:"agent_id"`
		RuntimeID  string `json:"runtime_id"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.IssueID == "" || resp.IssueKey == "" || resp.TaskID == "" {
		t.Fatalf("dispatch response should include issue and task identity: %+v", resp)
	}
	if resp.TaskStatus != "queued" || resp.AgentID != agentID || resp.RuntimeID != runtimeID {
		t.Fatalf("dispatch response mismatch: %+v", resp)
	}

	var queueStatus, issueTitle string
	if err := testPool.QueryRow(ctx, `
		SELECT atq.status, i.title
		FROM agent_task_queue atq
		JOIN issue i ON i.id = atq.issue_id
		WHERE atq.id = $1
	`, resp.TaskID).Scan(&queueStatus, &issueTitle); err != nil {
		t.Fatalf("load queued dispatch task: %v", err)
	}
	if queueStatus != "queued" || issueTitle != "Workbench local Codex validation test" {
		t.Fatalf("queued task row mismatch: status=%q title=%q", queueStatus, issueTitle)
	}

	var projectRepoURL string
	if err := testPool.QueryRow(ctx, `
		SELECT COALESCE(pr.resource_ref->>'url', '')
		FROM agent_task_queue atq
		JOIN issue i ON i.id = atq.issue_id
		JOIN project_resource pr ON pr.project_id = i.project_id
		WHERE atq.id = $1 AND pr.resource_type = 'github_repo'
	`, resp.TaskID).Scan(&projectRepoURL); err != nil {
		t.Fatalf("load workbench project repo resource: %v", err)
	}
	if projectRepoURL != defaultAgentBoardDemoProjectRepoURL {
		t.Fatalf("workbench dispatch should attach demo repo resource, got %q", projectRepoURL)
	}

	claimW := httptest.NewRecorder()
	claimReq := newDaemonTokenRequest("POST", "/api/daemon/runtimes/"+runtimeID+"/claim", nil, testWorkspaceID, daemonID)
	claimReq = withURLParam(claimReq, "runtimeId", runtimeID)
	testHandler.ClaimTaskByRuntime(claimW, claimReq)
	if claimW.Code != http.StatusOK {
		t.Fatalf("ClaimTaskByRuntime: expected 200, got %d: %s", claimW.Code, claimW.Body.String())
	}
	var claimResp struct {
		Task *struct {
			ID    string     `json:"id"`
			Repos []RepoData `json:"repos"`
		} `json:"task"`
	}
	if err := json.NewDecoder(claimW.Body).Decode(&claimResp); err != nil {
		t.Fatalf("decode claim response: %v", err)
	}
	if claimResp.Task == nil || claimResp.Task.ID != resp.TaskID {
		t.Fatalf("claim should return the dispatched Workbench task, got %+v", claimResp.Task)
	}
	if len(claimResp.Task.Repos) != 1 || claimResp.Task.Repos[0].URL != defaultAgentBoardDemoProjectRepoURL {
		t.Fatalf("claim should expose the Workbench repo as a task-scoped repo, got %+v", claimResp.Task.Repos)
	}
}

func TestDispatchAgentBoardDemoCodexTaskBootstrapsMissingLocalAgent(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	const daemonID = "workbench-dispatch-bootstrap-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (bootstrap test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title = 'Workbench local Codex bootstrap test'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/dispatch-codex", bytes.NewBufferString(`{"title":"Workbench local Codex bootstrap test"}`))
	w := httptest.NewRecorder()

	testHandler.DispatchAgentBoardDemoCodexTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("DispatchAgentBoardDemoCodexTask: expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		AgentID   string `json:"agent_id"`
		RuntimeID string `json:"runtime_id"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.AgentID == "" || resp.RuntimeID != runtimeID {
		t.Fatalf("dispatch should create a local Codex agent on the online runtime: %+v", resp)
	}

	var agentName string
	if err := testPool.QueryRow(ctx, `
		SELECT name
		FROM agent
		WHERE id = $1 AND runtime_id = $2 AND archived_at IS NULL
	`, resp.AgentID, runtimeID).Scan(&agentName); err != nil {
		t.Fatalf("load bootstrapped agent: %v", err)
	}
	if agentName == "" {
		t.Fatal("bootstrapped agent should have a name")
	}
}

func TestStartAgentBoardDemoTaskDispatchesCodexAndLinksBoardCard(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	const daemonID = "workbench-start-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (start test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	var agentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, description, runtime_mode, runtime_config,
			runtime_id, visibility, max_concurrent_tasks, owner_id,
			instructions, custom_env, custom_args
		)
		VALUES ($1, 'Codex Start Test', '', 'local', '{}'::jsonb, $2, 'workspace', 1, $3, '', '{}'::jsonb, '[]'::jsonb)
		RETURNING id
	`, testWorkspaceID, runtimeID, testUserID).Scan(&agentID); err != nil {
		t.Fatalf("insert codex agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title LIKE '[MUL-4101]%'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE id = $1`, agentID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", bytes.NewBufferString(`{"title":"Add local workflow evidence","project":"demo-repository","priority":"High","assignee":"Codex"}`))
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-4101/start-codex", nil)
	w := httptest.NewRecorder()

	testHandler.StartAgentBoardDemoTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("StartAgentBoardDemoTask: expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Snapshot agentBoardDemoResponse         `json:"snapshot"`
		Dispatch agentBoardDemoDispatchResponse `json:"dispatch"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Dispatch.IssueID == "" || resp.Dispatch.TaskID == "" || resp.Dispatch.RuntimeID != runtimeID {
		t.Fatalf("dispatch identity mismatch: %+v", resp.Dispatch)
	}
	runningColumn := resp.Snapshot.Columns[2]
	if runningColumn.ID != "running" || len(runningColumn.Tasks) != 1 {
		t.Fatalf("started task should be moved into running column: %+v", runningColumn)
	}
	startedTask := runningColumn.Tasks[0]
	if startedTask.ID != "task-4101" || startedTask.AgentTaskID != resp.Dispatch.TaskID || startedTask.IssueID != resp.Dispatch.IssueID {
		t.Fatalf("started board task should link issue/task identity: task=%+v dispatch=%+v", startedTask, resp.Dispatch)
	}
	if startedTask.AgentTaskStatus != "queued" || startedTask.IssueKey != resp.Dispatch.IssueKey || startedTask.RuntimeID != runtimeID {
		t.Fatalf("started board task should expose queued runtime state: %+v", startedTask)
	}
	if len(resp.Snapshot.Activity) == 0 || !strings.Contains(resp.Snapshot.Activity[0].Summary, "Started Codex") || resp.Snapshot.Activity[0].TaskKey != "MUL-4101" {
		t.Fatalf("start should prepend observable activity, got %+v", resp.Snapshot.Activity)
	}

	var queueStatus, issueTitle, issueDescription string
	if err := testPool.QueryRow(ctx, `
		SELECT atq.status, i.title, COALESCE(i.description, '')
		FROM agent_task_queue atq
		JOIN issue i ON i.id = atq.issue_id
		WHERE atq.id = $1
	`, resp.Dispatch.TaskID).Scan(&queueStatus, &issueTitle, &issueDescription); err != nil {
		t.Fatalf("load queued start task: %v", err)
	}
	if queueStatus != "queued" || issueTitle != "[MUL-4101] Add local workflow evidence" {
		t.Fatalf("queued start row mismatch: status=%q title=%q", queueStatus, issueTitle)
	}
	if !strings.Contains(issueDescription, "open a draft GitHub PR") || !strings.Contains(issueDescription, "/home/kwang/projects/demo-repository") {
		t.Fatalf("issue description should instruct PR creation against the managed repo, got %q", issueDescription)
	}
	if !strings.Contains(issueDescription, "Branch:") || !strings.Contains(issueDescription, "Validation:") || !strings.Contains(issueDescription, "Draft PR:") {
		t.Fatalf("issue description should require structured final report artifacts, got %q", issueDescription)
	}
	for _, phrase := range []string{
		"Agent orchestration stages:",
		"Agent initializer:",
		"Harness setup:",
		"Running agent:",
		"PR and feedback:",
	} {
		if !strings.Contains(issueDescription, phrase) {
			t.Fatalf("issue description should include orchestration guidance %q, got %q", phrase, issueDescription)
		}
	}

	var runID string
	var workPacket []byte
	if err := testPool.QueryRow(ctx, `
		SELECT id::text, work_packet
		FROM agent_run
		WHERE task_id = $1
	`, resp.Dispatch.TaskID).Scan(&runID, &workPacket); err != nil {
		t.Fatalf("start should materialize an agent_run before runtime claim: %v", err)
	}
	if !strings.Contains(string(workPacket), "repo_binding") || !strings.Contains(string(workPacket), "required_final_report") {
		t.Fatalf("initial work packet should describe reproducible run contract, got %s", string(workPacket))
	}
	if !strings.Contains(string(workPacket), "orchestration_stages") || !strings.Contains(string(workPacket), "agent_initializer") || !strings.Contains(string(workPacket), "pr_feedback") {
		t.Fatalf("initial work packet should include agent orchestration stages, got %s", string(workPacket))
	}
	var queuedEventCount int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM agent_run_event
		WHERE run_id = $1 AND event_type = 'queued'
	`, runID).Scan(&queuedEventCount); err != nil {
		t.Fatalf("count initial queued run event: %v", err)
	}
	if queuedEventCount != 1 {
		t.Fatalf("start should persist queued event immediately, got %d", queuedEventCount)
	}
}

func TestGetAgentBoardDemoRefreshesLinkedCodexTaskStatus(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	const daemonID = "workbench-status-refresh-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (status refresh test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	var agentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, description, runtime_mode, runtime_config,
			runtime_id, visibility, max_concurrent_tasks, owner_id,
			instructions, custom_env, custom_args
		)
		VALUES ($1, 'Codex Status Refresh Test', '', 'local', '{}'::jsonb, $2, 'workspace', 1, $3, '', '{}'::jsonb, '[]'::jsonb)
		RETURNING id
	`, testWorkspaceID, runtimeID, testUserID).Scan(&agentID); err != nil {
		t.Fatalf("insert codex agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title LIKE '[MUL-4101]%'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE id = $1`, agentID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", bytes.NewBufferString(`{"title":"Refresh queue status","project":"demo-repository","priority":"High","assignee":"Codex"}`))
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}
	startReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-4101/start-codex", nil)
	startW := httptest.NewRecorder()
	testHandler.StartAgentBoardDemoTask(startW, startReq)
	if startW.Code != http.StatusCreated {
		t.Fatalf("StartAgentBoardDemoTask: expected 201, got %d: %s", startW.Code, startW.Body.String())
	}
	var startResp agentBoardDemoStartTaskResponse
	if err := json.NewDecoder(startW.Body).Decode(&startResp); err != nil {
		t.Fatalf("decode start response: %v", err)
	}

	if _, err := testPool.Exec(ctx, `UPDATE agent_task_queue SET status = 'completed', started_at = now(), completed_at = now() WHERE id = $1`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("update queued task to completed: %v", err)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	getW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(getW, getReq)
	if getW.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemo: expected 200, got %d: %s", getW.Code, getW.Body.String())
	}
	var resp agentBoardDemoResponse
	if err := json.NewDecoder(getW.Body).Decode(&resp); err != nil {
		t.Fatalf("decode get response: %v", err)
	}
	runningTask := resp.Columns[2].Tasks[0]
	if runningTask.AgentTaskStatus != "completed" {
		t.Fatalf("linked board task should refresh to completed, got %+v", runningTask)
	}
	if runningTask.Assignees[0].State != "completed" {
		t.Fatalf("agent assignee state should refresh to completed, got %+v", runningTask.Assignees)
	}
}

func TestGetAgentBoardDemoHydratesLifecycleSummaryForDurableRun(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	agentBoardDemoStore.mu.Lock()
	agentBoardDemoStore.nextNumber = 9921
	agentBoardDemoStore.mu.Unlock()
	const daemonID = "workbench-lifecycle-summary-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (lifecycle summary test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	var agentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, description, runtime_mode, runtime_config,
			runtime_id, visibility, max_concurrent_tasks, owner_id,
			instructions, custom_env, custom_args
		)
		VALUES ($1, 'Codex Lifecycle Summary Test', '', 'local', '{}'::jsonb, $2, 'workspace', 1, $3, '', '{}'::jsonb, '[]'::jsonb)
		RETURNING id
	`, testWorkspaceID, runtimeID, testUserID).Scan(&agentID); err != nil {
		t.Fatalf("insert codex agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title LIKE '[MUL-9921]%'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE id = $1`, agentID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", bytes.NewBufferString(`{"title":"Show lifecycle on board","project":"demo-repository","priority":"High","assignee":"Codex"}`))
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}
	startReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-9921/start-codex", nil)
	startW := httptest.NewRecorder()
	testHandler.StartAgentBoardDemoTask(startW, startReq)
	if startW.Code != http.StatusCreated {
		t.Fatalf("StartAgentBoardDemoTask: expected 201, got %d: %s", startW.Code, startW.Body.String())
	}
	var startResp agentBoardDemoStartTaskResponse
	if err := json.NewDecoder(startW.Body).Decode(&startResp); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		UPDATE agent_task_queue
		SET status = 'running',
		    dispatched_at = COALESCE(dispatched_at, created_at + interval '1 second'),
		    started_at = COALESCE(started_at, created_at + interval '2 seconds'),
		    work_dir = '/tmp/multica-worktrees/mul-9921-lifecycle'
		WHERE id = $1
	`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("update task lifecycle state: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO task_message (task_id, seq, type, tool, content, input, output, created_at)
		VALUES ($1, 7, 'assistant', '', 'Waiting on browser validation before opening the draft PR.', '{}', '{}', now() - interval '16 minutes')
	`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("insert latest task message: %v", err)
	}

	resetAgentBoardDemoTestState(t)
	enableAgentBoardDemoDurableHydrationForTest(t)
	getReq := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board", nil)
	getW := httptest.NewRecorder()
	testHandler.GetAgentBoardDemo(getW, getReq)
	if getW.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemo: expected 200, got %d: %s", getW.Code, getW.Body.String())
	}
	var resp agentBoardDemoResponse
	if err := json.NewDecoder(getW.Body).Decode(&resp); err != nil {
		t.Fatalf("decode get response: %v", err)
	}
	task := findAgentBoardDemoTaskInColumn(resp, "running", "task-9921")
	if task.ID == "" {
		t.Fatalf("durable running task should hydrate into running column: %+v", resp.Columns)
	}
	if task.Lifecycle == nil {
		t.Fatalf("durable board task should expose lifecycle summary: %+v", task)
	}
	if task.Lifecycle.StageID != "pr_opened" || task.Lifecycle.Status != "pending" || !task.Lifecycle.Current {
		t.Fatalf("lifecycle should point to the next unmet PR stage, got %+v", task.Lifecycle)
	}
	if !strings.Contains(task.Lifecycle.LatestMessage, "browser validation") || !task.Lifecycle.Stale {
		t.Fatalf("lifecycle should expose stale latest agent feedback, got %+v", task.Lifecycle)
	}
}

func TestBuildAgentBoardDemoLifecycleSelectsCurrentStage(t *testing.T) {
	cases := []struct {
		name       string
		record     agentBoardDemoRunTaskRecord
		metadata   map[string]string
		wantStage  string
		wantState  string
		wantStatus string
	}{
		{
			name: "queued run waits for runtime claim",
			record: agentBoardDemoRunTaskRecord{
				Status:    "queued",
				CreatedAt: "2026-06-03T08:00:00Z",
			},
			metadata:   map[string]string{},
			wantStage:  "claimed",
			wantState:  "waiting",
			wantStatus: "pending",
		},
		{
			name: "claimed run waits for execution start",
			record: agentBoardDemoRunTaskRecord{
				Status:       "claimed",
				CreatedAt:    "2026-06-03T08:00:00Z",
				DispatchedAt: "2026-06-03T08:01:00Z",
			},
			metadata:   map[string]string{},
			wantStage:  "started",
			wantState:  "waiting",
			wantStatus: "pending",
		},
		{
			name: "started run waits for repo action",
			record: agentBoardDemoRunTaskRecord{
				Status:       "running",
				CreatedAt:    "2026-06-03T08:00:00Z",
				DispatchedAt: "2026-06-03T08:01:00Z",
				StartedAt:    "2026-06-03T08:02:00Z",
			},
			metadata:   map[string]string{},
			wantStage:  "repo_action",
			wantState:  "waiting",
			wantStatus: "pending",
		},
		{
			name: "repo action waits for pull request",
			record: agentBoardDemoRunTaskRecord{
				Status:       "running",
				CreatedAt:    "2026-06-03T08:00:00Z",
				DispatchedAt: "2026-06-03T08:01:00Z",
				StartedAt:    "2026-06-03T08:02:00Z",
				WorkDir:      "/tmp/multica-worktrees/mul-1234",
			},
			metadata:   map[string]string{},
			wantStage:  "pr_opened",
			wantState:  "waiting",
			wantStatus: "pending",
		},
		{
			name: "pull request waits for completion",
			record: agentBoardDemoRunTaskRecord{
				Status:       "running",
				CreatedAt:    "2026-06-03T08:00:00Z",
				DispatchedAt: "2026-06-03T08:01:00Z",
				StartedAt:    "2026-06-03T08:02:00Z",
				WorkDir:      "/tmp/multica-worktrees/mul-1234",
			},
			metadata: map[string]string{
				"pr_url": "https://github.com/GTLAW-PlatOps/demo-repository/pull/42",
			},
			wantStage:  "completed",
			wantState:  "waiting",
			wantStatus: "pending",
		},
		{
			name: "existing pull request update is explicit",
			record: agentBoardDemoRunTaskRecord{
				Status:       "completed",
				CreatedAt:    "2026-06-03T08:00:00Z",
				DispatchedAt: "2026-06-03T08:01:00Z",
				StartedAt:    "2026-06-03T08:02:00Z",
				CompletedAt:  "2026-06-03T08:10:00Z",
				WorkDir:      "/tmp/multica-worktrees/mul-1234",
			},
			metadata: map[string]string{
				"pr_url":    "https://github.com/GTLAW-PlatOps/demo-repository/pull/42",
				"pr_action": "updated",
			},
			wantStage:  "completed",
			wantState:  "done",
			wantStatus: "complete",
		},
		{
			name: "completed run reports terminal stage",
			record: agentBoardDemoRunTaskRecord{
				Status:       "completed",
				CreatedAt:    "2026-06-03T08:00:00Z",
				DispatchedAt: "2026-06-03T08:01:00Z",
				StartedAt:    "2026-06-03T08:02:00Z",
				CompletedAt:  "2026-06-03T08:10:00Z",
				WorkDir:      "/tmp/multica-worktrees/mul-1234",
			},
			metadata: map[string]string{
				"pr_url": "https://github.com/GTLAW-PlatOps/demo-repository/pull/42",
			},
			wantStage:  "completed",
			wantState:  "done",
			wantStatus: "complete",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			timeline := buildAgentBoardDemoTimeline(tc.record, tc.metadata)
			lifecycle := buildAgentBoardDemoLifecycle(timeline, nil)
			if lifecycle == nil {
				t.Fatalf("expected lifecycle summary for %s", tc.name)
			}
			if lifecycle.StageID != tc.wantStage || lifecycle.State != tc.wantState || lifecycle.Status != tc.wantStatus {
				t.Fatalf("unexpected lifecycle: got %+v, want stage=%s state=%s status=%s", lifecycle, tc.wantStage, tc.wantState, tc.wantStatus)
			}
		})
	}
}

func TestBuildAgentBoardDemoTimelineDistinguishesExistingPRUpdate(t *testing.T) {
	record := agentBoardDemoRunTaskRecord{
		Status:       "completed",
		CreatedAt:    "2026-06-03T08:00:00Z",
		DispatchedAt: "2026-06-03T08:01:00Z",
		StartedAt:    "2026-06-03T08:02:00Z",
		CompletedAt:  "2026-06-03T08:10:00Z",
		WorkDir:      "/tmp/multica-worktrees/mul-1234",
	}
	metadata := map[string]string{
		"pr_url": "https://github.com/GTLAW-PlatOps/demo-repository/pull/42",
	}
	finalReport := "There is already an open draft PR for this branch, so this run updated that PR rather than creating a duplicate."

	timeline := buildAgentBoardDemoTimeline(record, metadata, finalReport)
	prEvent := findAgentBoardDemoRunEvent(timeline, "pr_updated")
	if prEvent.ID == "" {
		t.Fatalf("timeline should record an existing PR update event, got %+v", timeline)
	}
	if prEvent.Label != "PR updated" || prEvent.Status != "complete" || !strings.Contains(prEvent.Detail, "/pull/42") {
		t.Fatalf("unexpected PR update event: %+v", prEvent)
	}
	if opened := findAgentBoardDemoRunEvent(timeline, "pr_opened"); opened.ID != "" {
		t.Fatalf("timeline should not call an existing PR update a newly opened PR: %+v", opened)
	}

	artifacts := buildAgentBoardDemoArtifacts(record, metadata, finalReport)
	prArtifact := findAgentBoardDemoArtifact(artifacts, "pull_request")
	if prArtifact.Label != "Draft PR updated" {
		t.Fatalf("PR artifact should label existing PR update, got %+v", prArtifact)
	}

	ledgerEvents := buildAgentBoardDemoLedgerEvents(record, metadata, finalReport, artifacts)
	foundLedgerUpdate := false
	for _, event := range ledgerEvents {
		if event.Type == "pr_updated" {
			foundLedgerUpdate = true
			if event.Summary != "Draft PR updated" || !strings.Contains(event.Detail, "/pull/42") {
				t.Fatalf("unexpected ledger PR update event: %+v", event)
			}
		}
		if event.Type == "pr_opened" {
			t.Fatalf("ledger should not call an existing PR update a newly opened PR: %+v", event)
		}
	}
	if !foundLedgerUpdate {
		t.Fatalf("ledger events should include pr_updated, got %+v", ledgerEvents)
	}
}

func TestAgentBoardDemoValidationEvidenceAcceptsCIPassedLine(t *testing.T) {
	finalReport := "Completed the issue and posted the required Multica result comment.\n\nDraft PR: https://github.com/GTLAW-PlatOps/demo-repository/pull/29\n\nNote: `Proof HTML` passed; existing `Auto Assign` workflow failed on the PR event because the action expects issue context."

	validation := agentBoardDemoValidationEvidence(nil, finalReport)
	if validation == "" || !strings.Contains(validation, "Proof HTML") {
		t.Fatalf("expected CI pass line as validation evidence, got %q", validation)
	}

	policies := buildAgentBoardDemoPolicyGates(
		agentBoardDemoTask{AgentTaskID: "task-1"},
		&agentBoardDemoRunTaskRecord{WorkDir: "/tmp/workdir"},
		map[string]string{"pr_url": "https://github.com/GTLAW-PlatOps/demo-repository/pull/29"},
		finalReport,
	)
	if got := findAgentBoardDemoPolicy(policies, "validation_before_complete"); got.Status != "pass" || !strings.Contains(got.Detail, "Proof HTML") {
		t.Fatalf("validation policy should pass from CI evidence: %+v", got)
	}
	if got := findAgentBoardDemoPolicy(policies, "external_checks_review"); got.Status != "warn" || !strings.Contains(got.Detail, "Auto Assign") {
		t.Fatalf("external check policy should warn from failed workflow evidence: %+v", got)
	}

	artifacts := buildAgentBoardDemoArtifacts(agentBoardDemoRunTaskRecord{}, map[string]string{}, finalReport)
	if got := findAgentBoardDemoArtifact(artifacts, "external_checks"); got.Value == "" || !strings.Contains(got.Value, "Auto Assign") {
		t.Fatalf("external check artifact should preserve failed workflow evidence: %+v", got)
	}
}

func TestGetAgentBoardDemoTaskRunShowsDurableArtifactsAndUsage(t *testing.T) {
	resetAgentBoardDemoTestState(t)
	ctx := context.Background()
	agentBoardDemoStore.mu.Lock()
	agentBoardDemoStore.nextNumber = 9901
	agentBoardDemoStore.mu.Unlock()
	const daemonID = "workbench-run-detail-test-daemon"
	var runtimeID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, daemon_id, name, runtime_mode, provider,
			status, device_info, metadata, last_seen_at, owner_id
		)
		VALUES ($1, $2, 'Codex (run detail test)', 'local', 'codex', 'online', '{}', '{}', now(), $3)
		RETURNING id
	`, testWorkspaceID, daemonID, testUserID).Scan(&runtimeID); err != nil {
		t.Fatalf("insert codex runtime: %v", err)
	}
	var agentID string
	if err := testPool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, description, runtime_mode, runtime_config,
			runtime_id, visibility, max_concurrent_tasks, owner_id,
			instructions, custom_env, custom_args
		)
		VALUES ($1, 'Codex Run Detail Test', '', 'local', '{}'::jsonb, $2, 'workspace', 1, $3, '', '{}'::jsonb, '[]'::jsonb)
		RETURNING id
	`, testWorkspaceID, runtimeID, testUserID).Scan(&agentID); err != nil {
		t.Fatalf("insert codex agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_task_queue WHERE runtime_id = $1`, runtimeID)
		_, _ = testPool.Exec(ctx, `DELETE FROM issue WHERE workspace_id = $1 AND title LIKE '[MUL-9901]%'`, testWorkspaceID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent WHERE id = $1`, agentID)
		_, _ = testPool.Exec(ctx, `DELETE FROM agent_runtime WHERE id = $1`, runtimeID)
	})

	createReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks", bytes.NewBufferString(`{"title":"Expose run lifecycle","project":"demo-repository","priority":"High","assignee":"Codex"}`))
	createW := httptest.NewRecorder()
	testHandler.CreateAgentBoardDemoTask(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAgentBoardDemoTask: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}
	startReq := httptest.NewRequest(http.MethodPost, "/api/demo/agent-board/tasks/task-9901/start-codex", nil)
	startW := httptest.NewRecorder()
	testHandler.StartAgentBoardDemoTask(startW, startReq)
	if startW.Code != http.StatusCreated {
		t.Fatalf("StartAgentBoardDemoTask: expected 201, got %d: %s", startW.Code, startW.Body.String())
	}
	var startResp agentBoardDemoStartTaskResponse
	if err := json.NewDecoder(startW.Body).Decode(&startResp); err != nil {
		t.Fatalf("decode start response: %v", err)
	}

	if _, err := testPool.Exec(ctx, `
		UPDATE issue
		SET status = 'in_review',
		    metadata = jsonb_build_object(
				'branch', 'kev-26-run-detail',
				'commit_sha', '8c436a7',
				'pr_url', 'https://github.com/GTLAW-PlatOps/demo-repository/pull/14',
				'pr_number', 14,
				'changed_files', 'README.md'
			)
		WHERE id = $1
	`, startResp.Dispatch.IssueID); err != nil {
		t.Fatalf("update issue metadata: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		UPDATE agent_task_queue
		SET status = 'completed',
		    dispatched_at = COALESCE(dispatched_at, created_at + interval '1 second'),
		    started_at = COALESCE(started_at, created_at + interval '2 seconds'),
		    completed_at = created_at + interval '3 seconds',
		    work_dir = '/tmp/multica-worktrees/kev-26-run-detail',
		    result = '"Opened draft PR #14 with README.md changes"'::jsonb
		WHERE id = $1
	`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("update agent task completion: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO task_message (task_id, seq, type, tool, content, input, output)
		VALUES ($1, 1, 'assistant', '', E'Final report: opened draft PR #14.\nValidation: pnpm test -- workbench passed.', '{}', '{}')
	`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("insert task message: %v", err)
	}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO task_usage (task_id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens)
		VALUES ($1, 'codex', 'gpt-5.5', 94626, 773, 74752, 0)
	`, startResp.Dispatch.TaskID); err != nil {
		t.Fatalf("insert task usage: %v", err)
	}

	resetAgentBoardDemoTestState(t)
	enableAgentBoardDemoDurableHydrationForTest(t)
	req := httptest.NewRequest(http.MethodGet, "/api/demo/agent-board/tasks/task-9901/run", nil)
	w := httptest.NewRecorder()
	testHandler.GetAgentBoardDemoTaskRun(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GetAgentBoardDemoTaskRun: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp agentBoardDemoRunDetailResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Task.AgentTaskID != startResp.Dispatch.TaskID || resp.Issue.Key != startResp.Dispatch.IssueKey {
		t.Fatalf("run detail should link board task and issue: task=%+v issue=%+v", resp.Task, resp.Issue)
	}
	if resp.RunID == "" {
		t.Fatalf("run detail should expose durable run id")
	}
	for _, id := range []string{"queued", "initializing", "initialized", "claimed", "started", "repo_action", "file_write", "commit_created", "branch_pushed", "validation_passed", "pr_opened", "issue_moved_to_review", "completed"} {
		if findAgentBoardDemoRunEvent(resp.Timeline, id).ID == "" {
			t.Fatalf("timeline should include %q: %+v", id, resp.Timeline)
		}
	}
	if got := findAgentBoardDemoRunEvent(resp.Timeline, "initializing"); got.Status != "complete" || !strings.Contains(got.Detail, "repo binding") {
		t.Fatalf("initializer should record repo binding and policy preparation, got %+v", got)
	}
	if got := findAgentBoardDemoRunEvent(resp.Timeline, "initialized"); got.Status != "complete" || !strings.Contains(got.Detail, "/tmp/multica-worktrees/kev-26-run-detail") {
		t.Fatalf("initializer should record prepared worktree, got %+v", got)
	}
	if got := findAgentBoardDemoRunEvent(resp.Timeline, "pr_opened"); got.Status != "complete" || !strings.Contains(got.Detail, "/pull/14") {
		t.Fatalf("PR event should be complete with PR URL, got %+v", got)
	}
	if got := findAgentBoardDemoArtifact(resp.Artifacts, "worktree"); got.Value != "/tmp/multica-worktrees/kev-26-run-detail" {
		t.Fatalf("worktree artifact mismatch: %+v", got)
	}
	if got := findAgentBoardDemoArtifact(resp.Artifacts, "pull_request"); got.URL != "https://github.com/GTLAW-PlatOps/demo-repository/pull/14" {
		t.Fatalf("PR artifact mismatch: %+v", got)
	}
	if got := findAgentBoardDemoArtifact(resp.Artifacts, "validation"); got.Value != "pnpm test -- workbench passed." {
		t.Fatalf("validation artifact should fall back to the final report, got %+v", got)
	}
	if resp.UsageSummary.InputTokens != 94626 || resp.UsageSummary.CacheReadTokens != 74752 || resp.UsageSummary.TotalTokens != 170151 {
		t.Fatalf("usage summary mismatch: %+v", resp.UsageSummary)
	}
	if len(resp.Usage) != 1 || resp.Usage[0].Provider != "codex" || resp.Usage[0].Model != "gpt-5.5" {
		t.Fatalf("usage rows mismatch: %+v", resp.Usage)
	}
	if !strings.Contains(resp.FinalReport, "Final report") {
		t.Fatalf("final report should come from task messages, got %q", resp.FinalReport)
	}
	if !strings.Contains(resp.LatestMessage.Content, "Validation: pnpm test") || resp.LatestMessage.Time == "" || resp.LatestMessage.Stale {
		t.Fatalf("latest message should expose current agent status without stale flag for a completed run: %+v", resp.LatestMessage)
	}
	if got := findAgentBoardDemoPolicy(resp.PolicyGates, "isolated_worktree"); got.Status != "pass" || !got.Applied {
		t.Fatalf("isolated worktree policy should pass after work_dir is recorded: %+v", got)
	}
	if got := findAgentBoardDemoPolicy(resp.PolicyGates, "validation_before_complete"); got.Status != "pass" || !got.Applied || !strings.Contains(got.Detail, "pnpm test") {
		t.Fatalf("validation policy should pass from final report evidence: %+v", got)
	}

	var runID string
	var workPacket []byte
	if err := testPool.QueryRow(ctx, `
		SELECT id::text, work_packet
		FROM agent_run
		WHERE task_id = $1
	`, startResp.Dispatch.TaskID).Scan(&runID, &workPacket); err != nil {
		t.Fatalf("agent run ledger row should be materialized for task: %v", err)
	}
	if !strings.Contains(string(workPacket), "repo_binding") || !strings.Contains(string(workPacket), "validation_commands") {
		t.Fatalf("work packet should record reproducible run contract, got %s", string(workPacket))
	}
	for _, eventType := range []string{
		"queued",
		"initializing",
		"initialized",
		"claimed",
		"started",
		"repo_action",
		"validation_passed",
		"commit_created",
		"branch_pushed",
		"pr_opened",
		"issue_moved_to_review",
		"completed",
	} {
		var count int
		if err := testPool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM agent_run_event
			WHERE run_id = $1 AND event_type = $2
		`, runID, eventType).Scan(&count); err != nil {
			t.Fatalf("count run event %s: %v", eventType, err)
		}
		if count == 0 {
			t.Fatalf("run ledger should include %q event", eventType)
		}
	}
	for _, artifactType := range []string{"worktree", "branch", "commit", "pull_request", "changed_files", "validation", "final_report"} {
		var count int
		if err := testPool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM agent_run_artifact
			WHERE run_id = $1 AND type = $2
		`, runID, artifactType).Scan(&count); err != nil {
			t.Fatalf("count run artifact %s: %v", artifactType, err)
		}
		if count == 0 {
			t.Fatalf("run ledger should include %q artifact", artifactType)
		}
	}
	for _, policyID := range []string{"initializer_ready", "repo_binding", "isolated_worktree", "pr_before_review", "validation_before_complete", "token_budget"} {
		var status string
		if err := testPool.QueryRow(ctx, `
			SELECT status
			FROM agent_run_policy_decision
			WHERE run_id = $1 AND policy_id = $2
		`, runID, policyID).Scan(&status); err != nil {
			t.Fatalf("run policy decision %s should be persisted: %v", policyID, err)
		}
		if status == "" {
			t.Fatalf("run policy decision %s should have a status", policyID)
		}
	}

	runReq := httptest.NewRequest(http.MethodGet, "/api/workbench/runs/"+runID, nil)
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add("id", runID)
	runReq = runReq.WithContext(context.WithValue(runReq.Context(), chi.RouteCtxKey, routeCtx))
	runW := httptest.NewRecorder()
	testHandler.GetWorkbenchAgentRun(runW, runReq)
	if runW.Code != http.StatusOK {
		t.Fatalf("GetWorkbenchAgentRun: expected 200, got %d: %s", runW.Code, runW.Body.String())
	}
	var runResp agentBoardDemoRunDetailResponse
	if err := json.NewDecoder(runW.Body).Decode(&runResp); err != nil {
		t.Fatalf("decode run ledger response: %v", err)
	}
	if runResp.RunID != runID || runResp.Task.AgentTaskID != startResp.Dispatch.TaskID || runResp.Issue.Key != startResp.Dispatch.IssueKey {
		t.Fatalf("ledger response should link durable run, task, and issue: %+v", runResp)
	}
	if got := findAgentBoardDemoRunEvent(runResp.Timeline, "branch_pushed"); got.Status != "complete" || got.Detail != "kev-26-run-detail" {
		t.Fatalf("ledger response should include branch push event: %+v", got)
	}
	if got := findAgentBoardDemoRunEvent(runResp.Timeline, "initialized"); got.Status != "complete" || !strings.Contains(got.Detail, "/tmp/multica-worktrees/kev-26-run-detail") {
		t.Fatalf("ledger response should include initializer worktree evidence: %+v", got)
	}
	if got := findAgentBoardDemoArtifact(runResp.Artifacts, "pull_request"); got.URL != "https://github.com/GTLAW-PlatOps/demo-repository/pull/14" {
		t.Fatalf("ledger response should include PR artifact: %+v", got)
	}
	if runResp.UsageSummary.TotalTokens != 170151 {
		t.Fatalf("ledger response should include token usage, got %+v", runResp.UsageSummary)
	}
	if got := findAgentBoardDemoPolicy(runResp.PolicyGates, "token_budget"); got.Status != "pass" || !strings.Contains(got.Detail, "170151") {
		t.Fatalf("ledger response should include budget policy: %+v", got)
	}
	if got := findAgentBoardDemoPolicy(runResp.PolicyGates, "initializer_ready"); got.Status != "pass" || !got.Applied || !strings.Contains(got.Detail, "worktree") {
		t.Fatalf("ledger response should include initializer policy: %+v", got)
	}
}

func TestBuildAgentBoardDemoLedgerEventsIncludesInitializerStages(t *testing.T) {
	events := buildAgentBoardDemoLedgerEvents(agentBoardDemoRunTaskRecord{
		TaskID:       "agent-task-1",
		CreatedAt:    "2026-06-11T07:00:00Z",
		DispatchedAt: "2026-06-11T07:00:02Z",
		StartedAt:    "2026-06-11T07:00:03Z",
		WorkDir:      "/home/kwang/multica_workspaces/workspace/run/workdir",
		RuntimeName:  "Codex local runtime",
	}, map[string]string{
		"branch": "codex/kev-40-smoke-test",
	}, "", nil)

	initializing := findAgentBoardDemoLedgerEvent(events, "initializing")
	if initializing.Status != "complete" || !strings.Contains(initializing.Detail, "repo binding") {
		t.Fatalf("initializing event should record pre-agent repo and policy preparation: %+v", initializing)
	}
	initialized := findAgentBoardDemoLedgerEvent(events, "initialized")
	if initialized.Status != "complete" || !strings.Contains(initialized.Detail, "/home/kwang/multica_workspaces/workspace/run/workdir") {
		t.Fatalf("initialized event should record prepared isolated worktree: %+v", initialized)
	}
	if findAgentBoardDemoLedgerEvent(events, "initializing").Type == "" || findAgentBoardDemoLedgerEvent(events, "initialized").Type == "" {
		t.Fatalf("expected initializer stages in ledger events: %+v", events)
	}
}

func findAgentBoardDemoRepoHealthCheck(checks []agentBoardDemoRepoHealthCheck, id string) agentBoardDemoRepoHealthCheck {
	for _, check := range checks {
		if check.ID == id {
			return check
		}
	}
	return agentBoardDemoRepoHealthCheck{}
}

func findAgentBoardDemoTaskInColumn(resp agentBoardDemoResponse, columnID, taskID string) agentBoardDemoTask {
	for _, column := range resp.Columns {
		if column.ID != columnID {
			continue
		}
		for _, task := range column.Tasks {
			if task.ID == taskID {
				return task
			}
		}
	}
	return agentBoardDemoTask{}
}

func firstDuplicateAgentBoardDemoActivityID(activity []agentBoardDemoActivity) string {
	seen := make(map[string]struct{})
	for _, item := range activity {
		if _, ok := seen[item.ID]; ok {
			return item.ID
		}
		seen[item.ID] = struct{}{}
	}
	return ""
}

func findAgentBoardDemoRunEvent(events []agentBoardDemoRunEvent, id string) agentBoardDemoRunEvent {
	for _, event := range events {
		if event.ID == id {
			return event
		}
	}
	return agentBoardDemoRunEvent{}
}

func findAgentBoardDemoLedgerEvent(events []agentBoardDemoLedgerEvent, eventType string) agentBoardDemoLedgerEvent {
	for _, event := range events {
		if event.Type == eventType {
			return event
		}
	}
	return agentBoardDemoLedgerEvent{}
}

func findAgentBoardDemoArtifact(artifacts []agentBoardDemoArtifact, artifactType string) agentBoardDemoArtifact {
	for _, artifact := range artifacts {
		if artifact.Type == artifactType {
			return artifact
		}
	}
	return agentBoardDemoArtifact{}
}

func findAgentBoardDemoPolicy(policies []agentBoardDemoPolicy, id string) agentBoardDemoPolicy {
	for _, policy := range policies {
		if policy.ID == id {
			return policy
		}
	}
	return agentBoardDemoPolicy{}
}
