import http from "node:http";
import { chromium } from "@playwright/test";

const frontendPort = process.env.WORKBENCH_FRONTEND_PORT || process.env.FRONTEND_PORT;
const baseUrl = process.env.WORKBENCH_URL || (frontendPort ? `http://localhost:${frontendPort}` : await resolveLocalWorkbenchBaseUrl());
const workbenchUrl = `${baseUrl}/workbench`;
const shouldDispatchCodex = process.env.WORKBENCH_SMOKE_DISPATCH_CODEX === "1";
const shouldStartCodex = process.env.WORKBENCH_SMOKE_START_CODEX === "1";
const shouldInspectRunDetail = shouldStartCodex || process.env.WORKBENCH_SMOKE_INSPECT_RUN === "1";
const shouldAllowDirtyRepo = process.env.WORKBENCH_SMOKE_ALLOW_DIRTY_REPO === "1";
const shouldWaitForCompletion = shouldStartCodex && process.env.WORKBENCH_SMOKE_SKIP_COMPLETION_WAIT !== "1";
const completionTimeoutMs = Number(process.env.WORKBENCH_SMOKE_COMPLETION_TIMEOUT_MS ?? 900_000);

const browser = await chromium.launch({
  headless: true,
  chromiumSandbox: false,
  args: ["--disable-setuid-sandbox", "--no-sandbox"],
});
const page = await browser.newPage({ viewport: { width: 1440, height: 960 } });
const consoleErrors = [];
const pageErrors = [];
const apiResponses = [];
let runLedgerResourceOk = !shouldInspectRunDetail;

page.on("console", (message) => {
  if (["error", "warning"].includes(message.type())) {
    const text = message.text();
    if (message.type() === "warning" && text.includes("was preloaded using link preload but not used")) return;
    consoleErrors.push(`${message.type()}: ${text}`);
  }
});
page.on("pageerror", (error) => pageErrors.push(error.message));
page.on("response", (response) => {
  if (response.url().includes("/api/demo/agent-board") || response.url().includes("/api/workbench/runs/")) {
    apiResponses.push({ method: response.request().method(), url: response.url(), status: response.status() });
  }
});

try {
  const ticketTitle = `Smoke test ticket ${Date.now()}`;

  await page.goto(workbenchUrl, { waitUntil: "domcontentloaded", timeout: 90_000 });
  await page.getByRole("heading", { name: "Atlas Project" }).waitFor({ timeout: 30_000 });
  await page.getByText("Local Codex runtime", { exact: true }).waitFor({ timeout: 10_000 });
  const runtimePanel = page.getByText("Local Codex runtime", { exact: true }).locator("xpath=ancestor::section[1]");
  await page.getByText("Managed project repo", { exact: true }).waitFor({ timeout: 10_000 });
  if (shouldStartCodex || shouldDispatchCodex) {
    await runtimePanel.getByText("online", { exact: true }).waitFor({ timeout: 10_000 });
  } else {
    await runtimePanel.getByText(/^(online|offline|missing)$/).waitFor({ timeout: 10_000 });
  }
  for (const label of ["Ready", "Assigned", "Running", "Review", "Done", "Live agent work", "Human gates", "GitHub remote", "Repo binding", "Working tree"]) {
    await page.getByText(label, { exact: false }).first().waitFor({ timeout: 10_000 });
  }
  if ((shouldStartCodex || shouldDispatchCodex) && shouldAllowDirtyRepo) {
    const dirtyOverride = page.getByRole("checkbox", { name: /Allow dirty checkout override/i });
    if ((await dirtyOverride.count()) > 0) {
      await dirtyOverride.check();
      await page.getByText("Ready with warnings", { exact: true }).waitFor({ timeout: 10_000 });
    }
  }
  await page.getByRole("button", { name: "New ticket" }).click();
  await page.getByRole("dialog", { name: "New ticket" }).getByLabel("Title").fill(ticketTitle);
  await page.getByRole("dialog", { name: "New ticket" }).getByRole("button", { name: "Create ticket" }).click();
  await page.getByText(/Created MUL-/).first().waitFor({ timeout: 10_000 });
  await page.getByText(ticketTitle, { exact: true }).waitFor({ timeout: 10_000 });

  const readyCard = page.getByText(ticketTitle, { exact: true }).locator("xpath=ancestor::article[1]");
  const targetColumn = shouldStartCodex ? page.getByRole("region", { name: "Running column" }) : page.getByRole("region", { name: "Review column" });
  await readyCard.dragTo(targetColumn);
  if (shouldStartCodex) {
    await page.getByText(/Started MUL-\d+ as [A-Z]+-\d+ \((queued|dispatched|running)\)/).first().waitFor({ timeout: 10_000 });
    await targetColumn.getByText(ticketTitle, { exact: true }).waitFor({ timeout: 10_000 });
    const startedCard = page.getByText(ticketTitle, { exact: true }).locator("xpath=ancestor::article[1]");
    await startedCard.getByText(/\((running|completed)\)/).waitFor({ timeout: 45_000 });
    await startedCard.getByText(/Queued|Claimed|Started|Repo action|PR (opened|updated)|Completed/).first().waitFor({ timeout: 45_000 });
    await page.getByText("Lifecycle feed", { exact: true }).waitFor({ timeout: 10_000 });
    if (shouldWaitForCompletion) {
      await waitForStartedRunCompletion(page, ticketTitle, completionTimeoutMs);
    }
  } else {
    await page.getByText(/Moved MUL-\d+ to Review/).first().waitFor({ timeout: 10_000 });
    await targetColumn.getByText(ticketTitle, { exact: true }).waitFor({ timeout: 10_000 });
  }

  if (shouldDispatchCodex) {
    await page.getByRole("button", { name: "Dispatch Codex run" }).click();
    await page.getByText(/Dispatched .+ to .+ \((queued|dispatched|running)\)/).first().waitFor({ timeout: 10_000 });
  }

  await page.reload({ waitUntil: "domcontentloaded", timeout: 90_000 });
  await page.getByRole("heading", { name: "Atlas Project" }).waitFor({ timeout: 30_000 });
  if (shouldStartCodex) {
    await page.getByText(ticketTitle, { exact: true }).first().waitFor({ timeout: 10_000 });
  } else {
    await page.getByRole("region", { name: "Review column" }).getByText(ticketTitle, { exact: true }).waitFor({ timeout: 10_000 });
  }

  if (shouldInspectRunDetail) {
    const inspectedCard = page.getByText(ticketTitle, { exact: true }).locator("xpath=ancestor::article[1]");
    await inspectedCard.getByRole("button", { name: /Open MUL-\d+ details/ }).click();
    const details = page.getByRole("dialog", { name: /MUL-\d+ details/ });
    await details.getByText(ticketTitle, { exact: true }).waitFor({ timeout: 10_000 });
    await details.getByText("Codex task", { exact: true }).waitFor({ timeout: 10_000 });
    for (const label of [
      "Current lifecycle",
      "Run timeline",
      "Queued",
      "Initializing",
      "Initialized",
      "Claimed",
      "Started",
      "Repo action",
      "Completed",
      "Artifacts",
      "Token usage",
      "Policy gates",
    ]) {
      await details.getByText(label, { exact: true }).first().waitFor({ timeout: 10_000 });
    }
    await details.getByText(/PR (opened|updated)/).first().waitFor({ timeout: 10_000 });
    for (const label of ["Explicit repo binding", "Isolated worktree per run", "PR artifact before review", "Validation evidence before complete"]) {
      await details.getByText(label, { exact: true }).waitFor({ timeout: 10_000 });
    }
    await details.getByText("Run initializer", { exact: true }).waitFor({ timeout: 10_000 });
    await details.getByText("Run initializer prepared workspace", { exact: true }).first().waitFor({ timeout: 10_000 });
    const runLink = details.getByRole("link", { name: /^[0-9a-f-]{36}$/ }).first();
    await runLink.waitFor({ timeout: 10_000 });
    const runHref = await runLink.getAttribute("href");
    if (!runHref) throw new Error("Run detail drawer did not expose a durable run link");
    const runResponse = await page.request.get(new URL(runHref, baseUrl).toString());
    runLedgerResourceOk = runResponse.ok();
    apiResponses.push({ method: "GET", url: runResponse.url(), status: runResponse.status() });
  }

  const getOk = apiResponses.some((response) => response.method === "GET" && response.status === 200);
  const runtimeOk = apiResponses.some((response) => response.method === "GET" && response.url.endsWith("/api/demo/agent-board/local-runtime") && response.status === 200);
  const repoHealthOk = apiResponses.some((response) => response.method === "GET" && response.url.endsWith("/api/demo/agent-board/repo-health") && response.status === 200);
  const createOk = apiResponses.some((response) => response.method === "POST" && response.url.endsWith("/api/demo/agent-board/tasks") && response.status === 201);
  const moveOk =
    shouldStartCodex || apiResponses.some((response) => response.method === "POST" && response.url.endsWith("/move") && response.status === 200);
  const startOk =
    !shouldStartCodex ||
    apiResponses.some((response) => response.method === "POST" && response.url.endsWith("/start-codex") && response.status === 201);
  const dispatchOk =
    !shouldDispatchCodex ||
    apiResponses.some((response) => response.method === "POST" && response.url.endsWith("/api/demo/agent-board/dispatch-codex") && response.status === 201);
  const runDetailOk =
    !shouldInspectRunDetail ||
    apiResponses.some((response) => response.method === "GET" && /\/api\/demo\/agent-board\/tasks\/[^/]+\/run$/.test(response.url) && response.status === 200);
  if (!getOk || !runtimeOk || !repoHealthOk || !createOk || !moveOk || !startOk || !dispatchOk || !runDetailOk || !runLedgerResourceOk) {
    throw new Error(
      `Expected board GET 200, runtime GET 200, repo health GET 200, create POST 201, move/start POST success, optional dispatch POST 201, optional run detail GET 200, and optional run resource GET 200 responses, got ${JSON.stringify(apiResponses)}`,
    );
  }
  if (pageErrors.length > 0 || consoleErrors.length > 0) {
    throw new Error(`Browser errors: ${JSON.stringify({ pageErrors, consoleErrors })}`);
  }

  console.log(`Workbench smoke passed: ${workbenchUrl}`);
} finally {
  await browser.close();
}

async function resolveLocalWorkbenchBaseUrl() {
  const defaultBaseUrl = "http://localhost:13000";
  if (await hasWorkbenchRoute(defaultBaseUrl)) return defaultBaseUrl;

  const candidatePorts = uniquePorts([
    14567,
    ...portRange(13001, 13099),
    ...portRange(14500, 14599),
  ]);
  for (const port of candidatePorts) {
    const candidateBaseUrl = `http://localhost:${port}`;
    const reachable = await hasWorkbenchRoute(candidateBaseUrl);
    if (reachable) {
      console.log(`Auto-detected Workbench at ${candidateBaseUrl}`);
      return candidateBaseUrl;
    }
  }
  return defaultBaseUrl;
}

async function waitForStartedRunCompletion(page, ticketTitle, timeoutMs) {
  const deadline = Date.now() + timeoutMs;
  let lastCardText = "";
  while (Date.now() < deadline) {
    await page.reload({ waitUntil: "domcontentloaded", timeout: 90_000 });
    await page.getByRole("heading", { name: "Atlas Project" }).waitFor({ timeout: 30_000 });
    const card = page.getByText(ticketTitle, { exact: true }).locator("xpath=ancestor::article[1]").first();
    await card.waitFor({ timeout: 10_000 });
    lastCardText = await card.innerText();
    if (/\((failed|error|cancelled|canceled)\)/i.test(lastCardText)) {
      throw new Error(`Codex run failed before completion: ${lastCardText}`);
    }
    if (/\(completed\)/i.test(lastCardText) && /Completed/.test(lastCardText)) {
      return;
    }
    await page.waitForTimeout(10_000);
  }
  throw new Error(`Timed out waiting for Codex run completion: ${lastCardText.slice(0, 500)}`);
}

function uniquePorts(ports) {
  return Array.from(new Set(ports));
}

function portRange(start, end) {
  return Array.from({ length: end - start + 1 }, (_, index) => start + index);
}

async function hasWorkbenchRoute(candidateBaseUrl) {
  return new Promise((resolve) => {
    let settled = false;
    const finish = (result) => {
      if (settled) return;
      settled = true;
      clearTimeout(timeout);
      resolve(result);
    };
    const timeout = setTimeout(() => {
      request.destroy();
      finish(false);
    }, 250);
    const request = http.get(`${candidateBaseUrl}/workbench`, (response) => {
      response.resume();
      finish(response.statusCode >= 200 && response.statusCode < 400);
    });
    request.on("error", () => {
      finish(false);
    });
  });
}
