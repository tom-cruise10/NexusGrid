#!/bin/sh
set -eu
case "${NEXUS_BROWSER:-chrome}" in
  chrome) exec /usr/local/bin/start-chrome ;;
  firefox) set -- /usr/local/bin/geckodriver --host 0.0.0.0 --port 4444 --allow-hosts localhost 127.0.0.1 "$(hostname)" ;;
  edge) set -- /usr/local/bin/msedgedriver --port=4444 --allowed-ips= ;;
  opera) set -- /usr/local/bin/operadriver --port=4444 --allowed-ips= ;;
  *) echo "Unknown NEXUS_BROWSER: $NEXUS_BROWSER" >&2; exit 2 ;;
esac
export NEXUS_FORCE_DISPLAY=true
exec /usr/local/bin/start-chrome "$@"
