#!/usr/bin/env bash
set -euo pipefail

: "${NEXUS_GRID_ORIGIN:?Set the public HTTPS origin}"
: "${NEXUS_GRID_NETWORK:?Set the browser container network}"
: "${NEXUS_GRID_INSTANCE:?Set a unique grid instance name}"

grid_args=(
  -listen 127.0.0.1:4444 -conf /etc/nexus-grid/browsers.json
  -container-network "$NEXUS_GRID_NETWORK" -grid-instance "$NEXUS_GRID_INSTANCE"
  -disable-privileged -config-reload-interval 2s -limit "${NEXUS_GRID_LIMIT:-5}"
  -limit-file /etc/nexus-grid/limit.json -max-session-age "${NEXUS_GRID_MAX_SESSION_AGE:-2h}"
  -log-output-dir /var/lib/nexus-grid/logs -video-output-dir /var/lib/nexus-grid/video
)
ui_args=(
  -selenoid-uri http://127.0.0.1:4444 -login-origin "$NEXUS_GRID_ORIGIN"
  -login-db /var/lib/nexus-grid/accounts.db -login-admin "${NEXUS_GRID_ADMIN_USER:-admin}"
  -login-admin-password-file /run/secrets/grid_admin_password
  "-login-signup=${NEXUS_GRID_SIGNUP:-false}"
  -admin-browser-config /etc/nexus-grid/browsers.json -admin-limit-file /etc/nexus-grid/limit.json
)
if [[ -n "${NEXUS_GRID_BROWSER_MCP_URI:-}" ]]; then
  ui_args+=(-browser-mcp-uri "$NEXUS_GRID_BROWSER_MCP_URI")
fi
mkdir -p /var/lib/nexus-grid/{logs,video}
nexus-grid-core "${grid_args[@]}" &
grid_pid=$!
nexus-grid-ui "${ui_args[@]}" &
ui_pid=$!

shutdown() {
  kill -TERM "$grid_pid" "$ui_pid" 2>/dev/null || true
  wait "$grid_pid" "$ui_pid" 2>/dev/null || true
}
trap 'shutdown; exit 0' TERM INT
status=0
wait -n "$grid_pid" "$ui_pid" || status=$?
shutdown
if [[ "$status" == 0 ]]; then exit 1; fi
exit "$status"
