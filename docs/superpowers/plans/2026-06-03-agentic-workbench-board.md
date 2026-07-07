# Agentic Workbench Board Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a no-auth local workbench route that shows a project-management board where agents are first-class assignees.

**Architecture:** Add a public, non-sensitive demo backend endpoint that returns a board snapshot. Add a Next.js `/workbench` route that fetches that endpoint through the existing web rewrite path and renders workflow-state columns with agent-aware cards plus a live agent activity/approval rail.

**Tech Stack:** Go Chi handler, Next.js App Router, TypeScript React, Tailwind CSS, Vitest, Go tests.

---

### Task 1: Backend Demo Snapshot

**Files:**
- Create: `server/internal/handler/agent_board_demo.go`
- Create: `server/internal/handler/agent_board_demo_test.go`
- Modify: `server/cmd/server/router.go`

- [ ] Write a failing handler test asserting `GET /api/demo/agent-board` payload contains workflow columns, active agents, and approvals.
- [ ] Implement `Handler.GetAgentBoardDemo`.
- [ ] Register `/api/demo/agent-board` outside authenticated routes.
- [ ] Run `cd server && go test ./internal/handler -run TestGetAgentBoardDemo`.

### Task 2: Frontend Workbench Route

**Files:**
- Create: `apps/web/app/(landing)/workbench/page.tsx`
- Create: `apps/web/features/workbench/agentic-board-page.tsx`
- Create: `apps/web/features/workbench/agentic-board-page.test.tsx`

- [ ] Write a failing Vitest test that mocks `/api/demo/agent-board` and asserts workflow columns, agent chips, and approval rail render.
- [ ] Implement `AgenticBoardPage` as a client component.
- [ ] Add `/workbench` route page with metadata.
- [ ] Run `pnpm --filter @multica/web exec vitest run features/workbench/agentic-board-page.test.tsx`.

### Task 3: Route Reservation

**Files:**
- Modify: `server/internal/handler/reserved_slugs.json`
- Generate: `packages/core/paths/reserved-slugs.ts`

- [ ] Add `workbench` as a reserved platform route.
- [ ] Run `pnpm generate:reserved-slugs`.

### Task 4: Verification And Local Run

- [ ] Run focused Go test.
- [ ] Run focused web test.
- [ ] Run `pnpm --filter @multica/web typecheck`.
- [ ] Run `pnpm --filter @multica/web build` if typecheck is clean.
- [ ] Start the local app with the repo-supported command and report the URL.
