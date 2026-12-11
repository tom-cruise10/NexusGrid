#!/usr/bin/env bash
set -euo pipefail
container=$(docker run -d -p 127.0.0.1::8932 "${1:?Connector image required}")
endpoint="http://$(docker port "$container" 8932/tcp)/mcp"
response=$(mktemp)
trap 'rm -f "$response"; docker rm -f "$container" >/dev/null' EXIT
mock_request='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"nexus-ci","version":"1"}}}'
for attempt in {1..20}; do
  if [[ "$(docker inspect -f "{{.State.Running}}" "$container")" != true ]]; then break; fi
  if curl -fsS --max-time 5 -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -d "$mock_request" "$endpoint" > "$response" 2>/dev/null && grep -q '"protocolVersion"' "$response"; then
    exit 0
  fi
  sleep 1
done
docker logs --tail 30 "$container"
exit 1
