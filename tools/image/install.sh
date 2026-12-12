#!/usr/bin/env bash
# Installs the image job's tools into .tools/image, each by exact version and sha256 (E6, E8):
# hadolint (A6), trivy (E7, E8) and container-structure-test (H7), for Linux amd64/arm64 and
# macOS arm64. A new version changes its version and all three checksums below; take them from the
# release's own checksum file. Written for bash 3.2 (macOS) too.
set -euo pipefail

dir=.tools/image
mkdir -p "$dir"

hadolint_version=2.16.1
trivy_version=0.77.0
cst_version=1.22.1

case "$(uname -s)/$(uname -m)" in
  Linux/x86_64)
    hadolint_asset=hadolint-linux-x86_64
    hadolint_sha=a61d39d96e6567f80066a978f37374116392ebae7024f1e09130eb1c96402244
    trivy_asset=Linux-64bit
    trivy_sha=c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6
    cst_asset=linux-amd64
    cst_sha=fa35e89512a8978585f76cf41397956d2e3a30c62c2ad3fb857b1597074d14ca ;;
  Linux/aarch64)
    hadolint_asset=hadolint-linux-arm64
    hadolint_sha=1456de767eff1cdd566a4a2f73d600f98d9f7af7e010212de98b40a02e02802e
    trivy_asset=Linux-ARM64
    trivy_sha=fd74c0251b136a68532f1cdbe38c3a52c2da1b4f11b0b81f643babfbc36ca595
    cst_asset=linux-arm64
    cst_sha=801826ed107222120eb6df8c143b7de752cfebbe3aebfeea576e7098486917c2 ;;
  Darwin/arm64)
    hadolint_asset=hadolint-macos-arm64
    hadolint_sha=9c04539bd0eb6306b07bb42431013ddc2099f3d3e2363449df11709008d61712
    trivy_asset=macOS-ARM64
    trivy_sha=83a0ed9b360e31c07b9bdfed3dadea01136f83fbe3b7f6f57112b2aa033783c5
    cst_asset=darwin-arm64
    cst_sha=ba00172029ecec3afda7fd93a5eee7cdaef710196df7103689da3386eba56b0a ;;
  *) echo "image tools: no pinned build for $(uname -s)/$(uname -m)"; exit 2 ;;
esac

# fetch <url> <sha256> <file>: download, then refuse anything whose checksum differs.
fetch() {
  curl -fsSL --retry 3 -o "$3.part" "$1"
  if ! echo "$2  $3.part" | shasum -a 256 -c --status; then
    rm -f "$3.part"; echo "image tools: checksum mismatch for $1"; exit 2
  fi
  mv "$3.part" "$3"
}

gh=https://github.com
if [ "$(cat "$dir/hadolint.version" 2>/dev/null)" != "$hadolint_version" ]; then
  fetch "$gh/hadolint/hadolint/releases/download/v$hadolint_version/$hadolint_asset" "$hadolint_sha" "$dir/hadolint"
  chmod +x "$dir/hadolint"; echo "$hadolint_version" > "$dir/hadolint.version"
fi
if [ "$(cat "$dir/trivy.version" 2>/dev/null)" != "$trivy_version" ]; then
  fetch "$gh/aquasecurity/trivy/releases/download/v$trivy_version/trivy_${trivy_version}_$trivy_asset.tar.gz" "$trivy_sha" "$dir/trivy.tar.gz"
  tar -xzf "$dir/trivy.tar.gz" -C "$dir" trivy && rm "$dir/trivy.tar.gz"
  echo "$trivy_version" > "$dir/trivy.version"
fi
if [ "$(cat "$dir/cst.version" 2>/dev/null)" != "$cst_version" ]; then
  fetch "$gh/GoogleContainerTools/container-structure-test/releases/download/v$cst_version/container-structure-test-$cst_asset" "$cst_sha" "$dir/container-structure-test"
  chmod +x "$dir/container-structure-test"; echo "$cst_version" > "$dir/cst.version"
fi

echo "image tools: hadolint $hadolint_version, trivy $trivy_version, container-structure-test $cst_version"
