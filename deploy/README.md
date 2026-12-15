# deploy: the route from a release to a cluster on a private network

The pin poller of `docs/10-hosting-and-deploy.md` section 6 and the checks of section 9. Python
standard library and POSIX sh; the only other tool is `cosign`. Nothing here names a network:
everything comes from the environment.

| File | What it does |
|---|---|
| `ergon_deploy.py check` | Asks GitHub for the latest release (one conditional request). A newer stable release whose notes name exactly one image digest becomes the candidate: writes `ref` (image@digest) and `identity` (the release workflow at that tag) to `WORK_DIR`. Drafts, pre-releases and notes without one digest are refused and reported once. One exception: notes that name no digest yet, on a release published less than `DIGEST_WAIT_SECONDS` ago, are "not ready": nothing is pinned, refused, reported or remembered, and the next run looks again (the release workflow adds the digest to the notes some minutes after it publishes the release) |
| `verify.sh` | `cosign verify` and `cosign verify-attestation --type slsaprovenance1` on the candidate, for that exact signer. Writes `verify.rc` and `verify.log`; never fails by itself |
| `ergon_deploy.py apply` | Only when both checks passed: sets every pin line of the image in the pin file to `<version>@<digest>`, waits until the cluster runs that digest, runs the smoke and the stability window, and puts the previous pin back if any of them fails. Otherwise reports "NOT PINNED" and exits 1 |
| `ergon_deploy.py running-image [<digest>]` | DOD-P-6: every container of the image, init containers included, runs the digest (from the pods' `imageID`). Without a digest, the pin file's |
| `ergon_deploy.py smoke` | TS-15: `/up`, `/`, the List (`/tasks` sends a guest to `/login`, W5-12b), one MCP `initialize` with the smoke credential; with `SMOKE_AGENT_TOKEN_FILE`, also the smoke task (W4-16): `task_create` (tag `smoke`, a goal), `task_ready`, `queue_claim`, `attempt_finish` done, over MCP. Then the live list check: `ergon_broadcasts_published_total` rises within 10 s, `ergon_reverb_up` 1, no signal failed or dropped (metrics of every container port named `metrics`, by pod IP). The window runs it once, so a failure rolls the pin back |
| `ergon_deploy.py window` | DOD-R-8 (section 9 of the hosting doc): `/up`, restarts, new error kinds, the smoke once, and the 5xx rate at or under 2% from the metrics (W5-12c) |

## Environment

| Variable | For |
|---|---|
| `ERGON_REPO`, `ERGON_IMAGE` | `owner/ergon` and `ghcr.io/owner/ergon` |
| `WORK_DIR` | Shared by the three steps (default `/work`) |
| `PIN_REPO_API`, `PIN_FILE`, `PIN_BRANCH`, `PIN_TOKEN_FILE` | The GitOps repository's contents API (Forgejo or Gitea: `…/api/v1/repos/<owner>/<repo>`), the pin file's path, its branch, and a token that may change only that file |
| `NAMESPACE`, `SELECTOR`, `STATE_CONFIGMAP` | Where the app's pods are (`app=ergon`), and the ConfigMap the poller keeps its memory in. The service account needs get/list on pods, get on pods/log, and get/create/patch on that ConfigMap |
| `APP_URL`, `SMOKE_TOKEN_FILE` | The app as a client reaches it, and the smoke credential for the MCP call |
| `SMOKE_AGENT_TOKEN_FILE`, `SMOKE_LANE` | Optional: an agent credential with `produce` and `consume` for the smoke task, and the lane it files in (default `smoke`; the lane must exist, not be guarded, and the credential must be allowed in it). Unset: the task cycle is skipped |
| `NOTIFY_WEBHOOK` | Optional: a Discord-style webhook for every report |
| `WINDOW_SECONDS`, `WINDOW_INTERVAL`, `ROLLOUT_SECONDS` | 900, 30, 900 |
| `DIGEST_WAIT_SECONDS` | 3600: how long after `published_at` a release may have notes with no image digest before it is refused |

For a dry run or by hand: `PIN_FILE_LOCAL` (a pin file on disk), `STATE_FILE`, `RELEASE_FILE` (a
release as JSON, to offer the poller a pre-release or an unsigned digest), `PODS_FILE`
(`kubectl get pods -o json`, or `-` for stdin), `COSIGN` (the cosign command).

```sh
kubectl -n ergon get pods -l app=ergon -o json \
  | ERGON_IMAGE=ghcr.io/owner/ergon PODS_FILE=- python3 deploy/ergon_deploy.py running-image sha256:<digest>
```

Tests: `just deploy-test`.
