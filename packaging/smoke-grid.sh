#!/usr/bin/env bash
set -euo pipefail
image="${1:?combined image required}"
fixture=$(mktemp -d)
container=
cleanup() {
    if [[ -n "$container" ]]; then
        docker stop -t 3 "$container" >/dev/null 2>&1 || true
    fi
    unlink "$fixture/browsers.json"
    unlink "$fixture/password"
    rmdir "$fixture"
}
trap cleanup EXIT
printf '{}\n' > "$fixture/browsers.json"
printf 'fixture-admin-password\n' > "$fixture/password"
container=$(docker run -d --rm --init -p 127.0.0.1::8080 \
    -v /var/run/docker.sock:/var/run/docker.sock \
    -v "$fixture/browsers.json:/etc/nexus-grid/browsers.json:ro" \
    -v "$fixture/password:/run/secrets/grid_admin_password:ro" \
    -e NEXUS_GRID_ORIGIN=https://grid.example.test -e NEXUS_GRID_NETWORK=bridge \
    -e NEXUS_GRID_INSTANCE=nexus-packaging-smoke "$image")
address=$(docker port "$container" 8080/tcp)
for ((attempt=0; attempt<20; attempt++)); do
    if [[ "$(docker inspect --format '{{.State.Health.Status}}' "$container")" == healthy ]]; then
        [[ "$(curl -fsS -o /dev/null -w '%{http_code}' "http://$address/ping")" == 204 ]]
        [[ "$(curl -sS -o /dev/null -w '%{http_code}' "http://$address/status")" == 401 ]]
        echo 'Combined grid and UI are healthy; the gateway enforces sign-in'
        exit 0
    fi
    if docker exec "$container" wget -q -O /dev/null http://127.0.0.1:4444/ping >/dev/null 2>&1 &&
       [[ "$(curl -sS -o /dev/null -w '%{http_code}' "http://$address/ping" 2>/dev/null)" == 204 ]] &&
       [[ "$(curl -sS -o /dev/null -w '%{http_code}' "http://$address/status" 2>/dev/null)" == 401 ]]; then
        echo 'Combined grid and UI are healthy; the gateway enforces sign-in'
        exit 0
    fi
    sleep 1
done
docker logs --tail 30 "$container"
exit 1
