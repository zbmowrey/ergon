#!/usr/bin/env bash
# A1: two builds of the same source must be the same binary. Prints their sha256, and fails when the
# two files differ. Called by "just build-repro"; its canary is in tools/selftest/controls.sh.
# Usage: same.sh <build 1> <build 2>
set -euo pipefail

a="$(shasum -a 256 "$1" | cut -d' ' -f1)"
b="$(shasum -a 256 "$2" | cut -d' ' -f1)"
if [ "$a" != "$b" ]; then
  echo "A1: two clean builds differ ($a, $b)"
  exit 1
fi
echo "A1: two clean builds are the same, sha256 $a"
