#!/usr/bin/env bash
# Switch CT 102 between the normal and test llama-swap. Only one runs at a time:
# both use host port 9292, both GPUs, and the name `llama-swap` on the ai network.
#   ./switch.sh test | normal | status
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
normal="$here/../llama-swap"

case "${1:-status}" in
  test)
    docker compose --project-directory "$normal" stop llama-swap
    docker compose --project-directory "$here" up -d
    ;;
  normal)
    docker compose --project-directory "$here" stop llama-swap-test
    docker compose --project-directory "$normal" up -d
    ;;
  status) ;;
  *) echo "usage: $0 test|normal|status" >&2; exit 1 ;;
esac
docker ps -a --filter name='^llama-swap' --format '{{.Names}}\t{{.Status}}'
