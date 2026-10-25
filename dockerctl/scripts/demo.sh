#!/usr/bin/env sh
# Start two throw-away nginx containers so you can try dockerctl safely.
#   ./scripts/demo.sh up      create demo-web1 / demo-web2
#   ./scripts/demo.sh down    remove them
set -e
case "${1:-up}" in
  up)
    docker run -d --name demo-web1 -p 18081:80 nginx:alpine
    docker run -d --name demo-web2 -p 18082:80 nginx:alpine
    echo "Try:  ./run.sh list -f demo   |   ./run.sh restart demo-web1   |   ./run.sh restart -m demo -y"
    ;;
  down)
    docker rm -f demo-web1 demo-web2
    ;;
  *) echo "usage: $0 up|down" >&2; exit 2 ;;
esac
