#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Copyright © 2026 Benny Powers <web@bennypowers.com>

# Runs frontend tests against a live cem serve instance on a dynamic port.
#
# Usage: scripts/test-frontend.sh [test-command]
#   test-command  Shell command run from serve/ with CEM_TEST_PORT set.
#                 Defaults to `npm test`.
#
# Environment:
#   CEM_BIN  Path (relative to repo root) of the cem binary to serve with.
#            Defaults to dist/cem; container targets set this to the
#            cross-built Linux binary.
#
# Also used by the containerized targets (test-frontend-docker) so local
# runs and CI share the exact same server lifecycle.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TEST_CMD="${1:-npm test}"

PIDFILE=$(mktemp)
LOGFILE=$(mktemp)
cleanup() {
    if [ -f "$PIDFILE" ] && [ -s "$PIDFILE" ]; then
        PID=$(cat "$PIDFILE")
        # Trust the tracked PID: the basename of CEM_BIN may differ from
        # "cem", so matching on the process name would leak the server.
        if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
            echo "Stopping cem serve (PID $PID)..."
            kill "$PID" 2>/dev/null || true
            sleep 0.5
            kill -0 "$PID" 2>/dev/null && kill -9 "$PID" 2>/dev/null || true
        fi
    fi
    rm -f "$PIDFILE" "$LOGFILE"
}
trap cleanup EXIT
trap 'cleanup; exit 130' INT TERM

echo "Starting cem serve on dynamic port for tests..."
(cd serve/testdata/demo-routing && exec "$ROOT/${CEM_BIN:-dist/cem}" serve --port 0) >"$LOGFILE" 2>&1 &
echo $! >"$PIDFILE"

echo "Waiting for server to be ready..."
PID=$(cat "$PIDFILE")
TIMEOUT=30
ELAPSED=0
PORT=""
while [ "$ELAPSED" -lt "$TIMEOUT" ]; do
    if ! kill -0 "$PID" 2>/dev/null; then
        echo "ERROR: cem serve process (PID $PID) exited prematurely"
        echo "Server log:"
        cat "$LOGFILE"
        exit 1
    fi
    if [ -z "$PORT" ]; then
        # Parse the port cem serve logs at startup; avoids needing ss/lsof.
        # `|| true` because pipefail + set -e would kill the loop while the
        # line hasn't been logged yet.
        PORT=$(grep -o 'Server started on http://localhost:[0-9]*' "$LOGFILE" 2>/dev/null | tail -1 | grep -o '[0-9]*$' || true)
    fi
    if [ -n "$PORT" ] &&
        node -e "fetch('http://localhost:$PORT/__cem/api/health').then(r=>process.exit(r.ok?0:1),()=>process.exit(1))" >/dev/null 2>&1; then
        echo "Server is ready on port $PORT."
        break
    fi
    sleep 1
    ELAPSED=$((ELAPSED + 1))
done
if [ "$ELAPSED" -ge "$TIMEOUT" ]; then
    echo "ERROR: Server failed to start within ${TIMEOUT}s"
    echo "Hint: the ready port is parsed from the 'Server started on http://localhost:<port>' log line."
    echo "Server log:"
    cat "$LOGFILE"
    exit 1
fi

echo "Running frontend tests..."
cd serve && CEM_TEST_PORT=$PORT bash -c "$TEST_CMD"
