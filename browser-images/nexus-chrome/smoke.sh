#!/usr/bin/env bash
set -euo pipefail
image="${1:?image required}"
version="${2:?Chrome version required}"
root=$(cd -- "$(dirname -- "$0")" && pwd)
container=
cleanup() {
    if [[ -n "$container" ]]; then
        docker logs --tail 15 "$container" >&2 || true
        docker rm -f "$container" >/dev/null || true
    fi
}
trap cleanup EXIT
for mode in headless vnc; do
    enable_vnc=false
    if [[ "$mode" == vnc ]]; then enable_vnc=true; fi
    container=$(docker run -d --cap-add SYS_ADMIN --shm-size 256m \
        -p 127.0.0.1::4444 -p 127.0.0.1::7070 -p 127.0.0.1::5900 \
        -e "ENABLE_VNC=$enable_vnc" "$image")
    driver_port=$(docker port "$container" 4444/tcp)
    cdp_port=$(docker port "$container" 7070/tcp)
    vnc_port=$(docker port "$container" 5900/tcp)
    python3 "$root/smoke.py" "$version" "$mode" "${driver_port##*:}" "${cdp_port##*:}" "${vnc_port##*:}"
    docker stop -t 3 "$container" >/dev/null
    docker rm "$container" >/dev/null
    container=
done
