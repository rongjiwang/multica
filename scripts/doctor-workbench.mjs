import { readFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";

const backendUrl = normalizeBaseUrl(
  process.env.WORKBENCH_BACKEND_URL ||
    process.env.NEXT_PUBLIC_API_URL ||
    (process.env.WORKBENCH_BACKEND_PORT ? `http://localhost:${process.env.WORKBENCH_BACKEND_PORT}` : "http://localhost:18080"),
);
const profileName = process.env.MULTICA_PROFILE || process.env.WORKBENCH_MULTICA_PROFILE || "local";
const jsonOutput = process.argv.includes("--json");

const checks = [];
let profile = null;

await checkBackend();
await checkProfile();
await checkRuntime();
await checkRepoHealth();

const summary = summarize(checks);
const result = {
  summary,
  backend_url: backendUrl,
  profile: {
    name: profileName,
    path: profilePath(profileName),
    present: Boolean(profile),
    server_url: profile?.server_url ?? "",
    app_url: profile?.app_url ?? "",
    workspace_id: profile?.workspace_id ?? "",
    token_present: Boolean(profile?.token),
  },
  checks,
  next_moves: nextMoves(checks),
};

if (jsonOutput) {
  console.log(JSON.stringify(result, null, 2));
} else {
  printText(result);
}

async function checkBackend() {
  try {
    const response = await fetch(`${backendUrl}/health`, { signal: AbortSignal.timeout(3_000) });
    addCheck("backend", "Backend reachable", response.ok ? "pass" : "warn", `${backendUrl}/health returned ${response.status}`);
  } catch (error) {
    addCheck("backend", "Backend reachable", "fail", `Cannot reach ${backendUrl}: ${error.message}`);
  }
}

async function checkProfile() {
  try {
    profile = JSON.parse(await readFile(profilePath(profileName), "utf8"));
  } catch (error) {
    addCheck("profile", "Local daemon profile", "fail", `Missing or unreadable profile ${profilePath(profileName)}: ${error.message}`);
    return;
  }

  if (!profile.token) {
    addCheck("profile_token", "Profile token", "fail", "No PAT token saved in the profile");
  } else {
    addCheck("profile_token", "Profile token", "pass", "PAT token is present");
  }

  if (!profile.workspace_id) {
    addCheck("profile_workspace", "Profile workspace", "fail", "No workspace_id saved in the profile");
  } else {
    addCheck("profile_workspace", "Profile workspace", "pass", profile.workspace_id);
  }

  if (normalizeBaseUrl(profile.server_url || "") !== backendUrl) {
    addCheck(
      "profile_server_url",
      "Profile backend URL",
      "warn",
      `Profile points at ${profile.server_url || "(empty)"}; Workbench backend is ${backendUrl}`,
    );
  } else {
    addCheck("profile_server_url", "Profile backend URL", "pass", profile.server_url);
  }
}

async function checkRuntime() {
  let data;
  try {
    data = await getJSON("/api/demo/agent-board/local-runtime");
  } catch (error) {
    addCheck("codex_runtime", "Codex runtime", "fail", error.message);
    return;
  }

  const runtime = data.codex ?? {};
  if (runtime.available) {
    addCheck("codex_runtime", "Codex runtime", "pass", `${runtime.name || "Codex"} is online`);
    return;
  }

  const detail =
    runtime.status === "offline"
      ? `Runtime exists but is offline; last seen ${runtime.last_seen_at || "unknown"}`
      : "No online Codex runtime is registered";
  addCheck("codex_runtime", "Codex runtime", "fail", detail);
}

async function checkRepoHealth() {
  let data;
  try {
    data = await getJSON("/api/demo/agent-board/repo-health");
  } catch (error) {
    addCheck("repo_health", "Repo preflight", "fail", error.message);
    return;
  }

  for (const check of data.checks ?? []) {
    addCheck(`repo_${check.id}`, check.label, normalizeStatus(check.status), check.detail);
  }
  const summary = data.summary ?? {};
  addCheck("repo_health", "Repo preflight", summary.ready ? "pass" : "fail", `${summary.passed ?? 0}/${summary.total ?? 0} checks passed`);
}

async function getJSON(path) {
  const response = await fetch(`${backendUrl}${path}`, { signal: AbortSignal.timeout(5_000) });
  const body = await response.text();
  if (!response.ok) {
    throw new Error(`${path} returned ${response.status}: ${body.slice(0, 300)}`);
  }
  return JSON.parse(body);
}

function addCheck(id, label, status, detail) {
  checks.push({ id, label, status: normalizeStatus(status), detail: detail || "" });
}

function normalizeStatus(status) {
  if (status === "pass" || status === "ready") return "pass";
  if (status === "warn" || status === "warning") return "warn";
  return status === "fail" || status === "failed" ? "fail" : "warn";
}

function summarize(items) {
  const failed = items.filter((item) => item.status === "fail").length;
  const warnings = items.filter((item) => item.status === "warn").length;
  return {
    ready: failed === 0,
    status: failed > 0 ? "blocked" : warnings > 0 ? "warning" : "ready",
    passed: items.filter((item) => item.status === "pass").length,
    warnings,
    failed,
    total: items.length,
  };
}

function nextMoves(items) {
  const byID = new Map(items.map((item) => [item.id, item]));
  const moves = [];
  if (byID.get("backend")?.status === "fail") {
    moves.push("Start Workbench with `pnpm dev:workbench` and rerun this doctor command.");
  }
  if (byID.get("profile_token")?.status === "fail" || byID.get("profile_server_url")?.status !== "pass") {
    moves.push("Refresh the local profile with `multica --profile local --server-url <backend> login --token <PAT>`.");
  }
  if (byID.get("profile_workspace")?.status === "fail") {
    moves.push("Create or select a local workspace, then run `multica --profile local workspace switch <workspace>`.");
  }
  if (byID.get("codex_runtime")?.status === "fail") {
    moves.push("Restart the daemon with `multica daemon restart --profile local` and inspect `~/.multica/profiles/local/daemon.log` if it stops.");
  }
  for (const check of items) {
    if (check.id === "repo_working_tree" && check.status !== "pass") {
      moves.push("Resolve the managed project checkout or consciously enable the dirty checkout override for local smoke only.");
    }
    if (check.id === "repo_github_remote" && check.status !== "pass") {
      moves.push("Fix the managed repo GitHub remote or set `WORKBENCH_PROJECT_REPO_URL` to the expected repository.");
    }
  }
  if (moves.length === 0) {
    moves.push("Preflight is ready. Run `WORKBENCH_FRONTEND_PORT=13000 WORKBENCH_SMOKE_START_CODEX=1 pnpm smoke:workbench`.");
  }
  return Array.from(new Set(moves));
}

function printText(result) {
  const { summary } = result;
  console.log(`Workbench doctor: ${summary.status} (${summary.passed}/${summary.total} passed, ${summary.warnings} warnings, ${summary.failed} failed)`);
  console.log(`Backend: ${result.backend_url}`);
  console.log(`Profile: ${result.profile.name} (${result.profile.present ? "present" : "missing"})`);
  console.log("");
  for (const check of result.checks) {
    const marker = check.status === "pass" ? "PASS" : check.status === "warn" ? "WARN" : "FAIL";
    console.log(`${marker} ${check.label}: ${check.detail}`);
  }
  console.log("");
  console.log("Next moves:");
  for (const move of result.next_moves) {
    console.log(`- ${move}`);
  }
}

function profilePath(profile) {
  if (!profile) return join(homedir(), ".multica", "config.json");
  return join(homedir(), ".multica", "profiles", profile, "config.json");
}

function normalizeBaseUrl(value) {
  return String(value || "").replace(/\/+$/, "");
}
