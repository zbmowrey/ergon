#!/usr/bin/env bash
# Installs the lychee link checker into .tools/lychee by exact version and sha256, for the scheduled
# links job (docs/09-repo-guard-rails.md B7, decision PW-7c). Linux amd64/arm64 and macOS arm64. A
# new version changes the version and all three checksums below; take them from the release's own
# lychee-<target>.tar.gz.sha256 files. Written for bash 3.2 (macOS) too.
set -euo pipefail

dir=.tools/lychee
mkdir -p "$dir"
version=0.24.2

case "$(uname -s)/$(uname -m)" in
Linux/x86_64)
  target=x86_64-unknown-linux-gnu
  sha=1f4e0ef7f6554a6ed33dd7ac144fb2e1bbed98598e7af973042fc5cd43951c9a
  ;;
Linux/aarch64)
  target=aarch64-unknown-linux-gnu
  sha=91a7bd65685da41b90ccb9bc867a3d649a7818042dae04ff405e55a25bddee4c
  ;;
Darwin/arm64)
  target=aarch64-apple-darwin
  sha=c9d3740ea2d891854d37116c9fba840f37b6e7c89d330e7db84ac333631c4977
  ;;
*)
  echo "lychee tools: no pinned build for $(uname -s)/$(uname -m)"; exit 2
  ;;
esac

if [ "$(cat "$dir/lychee.version" 2>/dev/null)" != "$version" ]; then
  url="https://github.com/lycheeverse/lychee/releases/download/lychee-v$version/lychee-$target.tar.gz"
  curl -fsSL --retry 3 -o "$dir/lychee.tar.gz.part" "$url"
  if ! echo "$sha  $dir/lychee.tar.gz.part" | shasum -a 256 -c --status; then
    rm -f "$dir/lychee.tar.gz.part"
    echo "lychee tools: checksum mismatch for $url"; exit 2
  fi
  mv "$dir/lychee.tar.gz.part" "$dir/lychee.tar.gz"
  tar -xzf "$dir/lychee.tar.gz" -C "$dir" --strip-components 1 "lychee-$target/lychee" && rm "$dir/lychee.tar.gz"
  echo "$version" >"$dir/lychee.version"
fi
echo "lychee tools: lychee $version"
