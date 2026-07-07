#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO_ROOT"

if [ -f .git ]; then
  ENV_FILE="${ENV_FILE:-.env.worktree}"
else
  ENV_FILE="${ENV_FILE:-.env}"
fi

if [ ! -f "$ENV_FILE" ]; then
  if [ "$ENV_FILE" = ".env.worktree" ]; then
    echo "==> Worktree detected. Generating $ENV_FILE..."
    bash scripts/init-worktree-env.sh "$ENV_FILE"
  else
    echo "==> Creating $ENV_FILE from .env.example..."
    cp .env.example "$ENV_FILE"
  fi
fi

is_port_free() {
  local port="$1"
  node -e '
    const net = require("node:net");
    const port = Number(process.argv[1]);
    const server = net.createServer();
    server.once("error", () => process.exit(1));
    server.once("listening", () => server.close(() => process.exit(0)));
    server.listen(port, "127.0.0.1");
  ' "$port" >/dev/null 2>&1
}

first_free_port() {
  local start="$1"
  local count="$2"
  local end=$((start + count - 1))
  local port
  for port in $(seq "$start" "$end"); do
    if is_port_free "$port"; then
      echo "$port"
      return 0
    fi
  done
  echo "No free port in range ${start}-${end}" >&2
  return 1
}

set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

if [ -n "${WORKBENCH_BACKEND_PORT:-}" ]; then
  export PORT="$WORKBENCH_BACKEND_PORT"
else
  export PORT="$(first_free_port 18080 20)"
fi

if [ -n "${WORKBENCH_FRONTEND_PORT:-}" ]; then
  export FRONTEND_PORT="$WORKBENCH_FRONTEND_PORT"
else
  export FRONTEND_PORT="$(first_free_port 13000 20)"
fi
export FRONTEND_ORIGIN="http://localhost:${FRONTEND_PORT}"
export CORS_ALLOWED_ORIGINS="${CORS_ALLOWED_ORIGINS:-${FRONTEND_ORIGIN},http://localhost:3000}"
export NEXT_PUBLIC_API_URL="http://localhost:${PORT}"
export REMOTE_API_URL="${NEXT_PUBLIC_API_URL}"
export NEXT_PUBLIC_WS_URL="ws://localhost:${PORT}/ws"
export WORKBENCH_PROJECT_REPO_PATH="${WORKBENCH_PROJECT_REPO_PATH:-/home/kwang/projects/demo-repository}"
export WORKBENCH_PROJECT_REPO_URL="${WORKBENCH_PROJECT_REPO_URL:-https://github.com/GTLAW-PlatOps/demo-repository}"

if [ ! -d node_modules ]; then
  echo "==> Installing dependencies..."
  pnpm install
fi

echo "==> Ensuring local database is available..."
bash scripts/ensure-postgres.sh "$ENV_FILE"

echo "==> Running migrations..."
(cd server && go run ./cmd/migrate up)

echo ""
echo "Workbench local stack"
echo "  Frontend: http://localhost:${FRONTEND_PORT}/workbench"
echo "  Backend:  http://localhost:${PORT}"
echo "  Project repo: ${WORKBENCH_PROJECT_REPO_PATH}"
echo "  GitHub repo:  ${WORKBENCH_PROJECT_REPO_URL}"
echo "  Smoke:    WORKBENCH_FRONTEND_PORT=${FRONTEND_PORT} pnpm smoke:workbench"
echo ""
echo "Open the /workbench URL directly. The root URL enters the normal authenticated app."
echo ""

trap 'kill 0' EXIT
(cd server && go run ./cmd/server) &
pnpm dev:web &
wait
