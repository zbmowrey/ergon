#!/usr/bin/env bash
# Installs the OpenSSF Scorecard CLI into .tools/scorecard by exact version and sha256, for the
# scheduled floor and OSPS jobs (docs/09-repo-guard-rails.md 2.4). Linux amd64/arm64 and macOS
# arm64. A new version changes the version and all three checksums below; take them from the
# release's own scorecard_checksums.txt. Written for bash 3.2 (macOS) too.
set -euo pipefail

dir=.tools/scorecard
mkdir -p "$dir"
version=5.7.0

case "$(uname -s)/$(uname -m)" in
Linux/x86_64)
  asset=linux_amd64
  sha=3b08ec0a8681806c3e744ec9210742a502c7d66f06f25523b70f7128738235d3
  ;;
Linux/aarch64)
  asset=linux_arm64
  sha=4e1e472e629689aff5877ddf160e3df0d0bc9a94694342d91b17a5f3f83581e2
  ;;
Darwin/arm64)
  asset=darwin_arm64
  sha=5b9d68508787a16edadabc9559743d0ef8388b730dbccaaf3052788947050202
  ;;
*)
  echo "scorecard tools: no pinned build for $(uname -s)/$(uname -m)"; exit 2
  ;;
esac

if [ "$(cat "$dir/scorecard.version" 2>/dev/null)" != "$version" ]; then
  url="https://github.com/ossf/scorecard/releases/download/v$version/scorecard_${version}_$asset.tar.gz"
  curl -fsSL --retry 3 -o "$dir/scorecard.tar.gz.part" "$url"
  if ! echo "$sha  $dir/scorecard.tar.gz.part" | shasum -a 256 -c --status; then
    rm -f "$dir/scorecard.tar.gz.part"
    echo "scorecard tools: checksum mismatch for $url"; exit 2
  fi
  mv "$dir/scorecard.tar.gz.part" "$dir/scorecard.tar.gz"
  tar -xzf "$dir/scorecard.tar.gz" -C "$dir" scorecard && rm "$dir/scorecard.tar.gz"
  echo "$version" >"$dir/scorecard.version"
fi
echo "scorecard tools: scorecard $version"
