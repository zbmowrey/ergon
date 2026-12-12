#!/usr/bin/env bash
# Stand-in for the justfile's "scanners" prefix in the scan-failed canaries (09#10).
# Usage: scanfail-shim.sh <broken tool> go tool -modfile=<file> <tool> <args...>
# Runs the real scanner, except the broken one, which exits 2 as a tool that could not run does.
set -uo pipefail
broken="$1"; shift
if [ "$4" = "$broken" ]; then
  echo "$broken: simulated failure (could not run)" >&2; exit 2
fi
exec "$@"
