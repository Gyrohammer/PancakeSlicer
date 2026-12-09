#!/bin/sh
# Wrapper so the image gets stamped with the commit actually checked out.
#   ./dev.sh up -d --build   ./dev.sh down   ./dev.sh logs -f   ./dev.sh ps
set -eu
cd "$(dirname "$0")"
PANCAKE_REVISION=$(git rev-parse HEAD)
export PANCAKE_REVISION
exec docker compose "$@"
