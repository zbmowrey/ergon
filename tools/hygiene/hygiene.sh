#!/usr/bin/env bash
# Repository hygiene (09#4 A5, G2, E10), over the given files or, with none, every tracked file.
# Each check names its control; every check runs, and any finding fails (exit 1). Run by
# `just hygiene` (CI, check job) and `just hygiene-staged` (pre-commit hook).
#   A5/G2 large-file:   no file over 500 KB unless listed in tools/hygiene/large-files.txt
#   A5 case-conflict:   no two tracked paths that differ only in case
#   G2 conflict-marker: no merge conflict marker at the start of a line
#   A5 binary:          a binary file only of a type .gitattributes marks binary
#   A5/G2 private-key:  no private key block (E3 scans for every other secret)
#   E10 linkname:       no //go:linkname directive in Go code
set -uo pipefail

cd "$(dirname "$0")/../.." || exit 2
limit=512000
fail=0
found() {
  echo "$1"
  fail=1
}

files=()
if [ "$#" -gt 0 ]; then files=("$@"); else while IFS= read -r f; do files+=("$f"); done < <(git ls-files); fi
allowed_large="$(grep -v '^#' tools/hygiene/large-files.txt 2>/dev/null | sed '/^$/d')"

for f in "${files[@]}"; do
  [ -f "$f" ] || continue
  size="$(wc -c <"$f" | tr -d ' ')"
  if [ "$size" -gt "$limit" ] && ! grep -qxF -- "$f" <<<"$allowed_large"; then
    found "large-file: $f is $size bytes (limit $limit; list it in tools/hygiene/large-files.txt with a reason)"
  fi
  if grep -qE '^(<<<<<<<|>>>>>>>|\|\|\|\|\|\|\|) ' "$f" 2>/dev/null; then
    found "conflict-marker: $f: $(grep -nE '^(<<<<<<<|>>>>>>>|\|\|\|\|\|\|\|) ' "$f" | head -1 | cut -c1-60)"
  fi
  if [ "$size" -gt 0 ] && ! grep -qI . "$f"; then
    case "$f" in
    *.png | *.jpg | *.ico | *.woff2) ;;
    *) found "binary: $f is binary and not a type .gitattributes marks binary (png, jpg, ico, woff2)" ;;
    esac
  fi
  if grep -qE -- '-----BEGIN ([A-Z]+ )*PRIVATE KEY-----' "$f" 2>/dev/null; then
    found "private-key: $f holds a private key block"
  fi
  case "$f" in
  *.go) if grep -qE '^[[:space:]]*//go:linkname' "$f"; then found "linkname: $f uses //go:linkname (E10)"; fi ;;
  esac
done

dups="$(printf '%s\n' "${files[@]}" | tr '[:upper:]' '[:lower:]' | sort | uniq -d)"
if [ -n "$dups" ] && [ "$#" -eq 0 ]; then found "case-conflict: paths that differ only in case: $dups"; fi
if [ "$#" -gt 0 ]; then
  all="$(
    git ls-files
    printf '%s\n' "${files[@]}"
  )"
  dups="$(sort -u <<<"$all" | tr '[:upper:]' '[:lower:]' | sort | uniq -d)"
  [ -z "$dups" ] || found "case-conflict: paths that differ only in case: $dups"
fi

if [ "$fail" -eq 0 ]; then echo "hygiene: clean (${#files[@]} files)"; else echo "hygiene: findings"; fi
exit "$fail"
