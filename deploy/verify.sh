#!/bin/sh
# Step 2 of docs/10-hosting-and-deploy.md section 6: verify the candidate that ergon_deploy.py
# check wrote. Both checks bind the image digest to the release workflow at that release's tag:
#   cosign verify             the keyless signature
#   cosign verify-attestation the SLSA build provenance the release workflow pushed beside the
#                             image (what gh attestation verify checks, without a GitHub login)
# It never fails the job itself: it writes the exit status to verify.rc and the output to
# verify.log, and ergon_deploy.py apply reports a failure and pins nothing.
set -u
work="${WORK_DIR:-/work}"
cosign="${COSIGN:-cosign}"
issuer="${CERT_OIDC_ISSUER:-https://token.actions.githubusercontent.com}"
if [ ! -s "$work/ref" ]; then
  echo "verify: nothing to verify"
  exit 0
fi
ref="$(cat "$work/ref")"
identity="$(cat "$work/identity")"
echo "verify: $ref as $identity"
{
  "$cosign" verify "$ref" --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" >/dev/null &&
    "$cosign" verify-attestation --type slsaprovenance1 "$ref" \
      --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" >/dev/null
} >"$work/verify.log" 2>&1
rc=$?
echo "$rc" >"$work/verify.rc"
tail -n 5 "$work/verify.log"
echo "verify: exit $rc"
exit 0
