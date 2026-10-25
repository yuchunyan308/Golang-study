#!/usr/bin/env sh
# Download dependencies on first run, then run dockerctl with the given arguments.
# Usage: ./run.sh [list|restart ...]
set -e
cd "$(dirname "$0")"
if [ ! -f go.sum ]; then
  echo "First run: resolving dependencies (needs network access)..." >&2
  go mod tidy
fi
exec go run . "$@"
