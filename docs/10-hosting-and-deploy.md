# Hosting and deploying Ergon

Status: draft (doc task T15, 2026-12-11). Nothing here is built yet (D-00). This guide is meant
for the public repo, so it names no real host, address or secret (D-19). Our own cluster's
filled-in checklist lives outside the repo. Placeholders: `ergon.example.com` for the name,
`<ns>` for the namespace.

Sources: `adr/ADR-001-stack.md` (Laravel Go v0.3.0 and MCP Go SDK v1.9.1, read 2026-12-11),
`09-repo-guard-rails.md` (release pipeline), `03-definition-of-done.md` (DOD-R, TS-15).
Decisions: D-33 to D-38 in `decisions.md`. Everything that was marked **(phase 1 checks)** has been run in build phase 1; where a run disagreed with the
text, the text is corrected (decisions W1-18a to W1-18d).

## 1. What runs

Ergon is one Go binary in one container image. Every process below is a command of that binary,
so a deployment pins **one image digest** and runs it several ways (ADR-001 section 8).

| Process | Command (confirmed, W1-14) | Replicas | Why |
|---|---|---|---|
| migrate | `ergon migrate --force` | runs once before the others start | Schema changes land before any new code serves (DOD-R-5) |
| web | `ergon serve --quiet` | 1 | Inertia pages, REST API under `/api`, MCP at `/mcp`, health endpoints |
| worker | `ergon queue:work --quiet --sleep=1` | 1 | Broadcasts and background jobs. Live props need it: without a worker, no change signal reaches a browser |
| reverb | `ergon reverb:start --quiet` | **exactly 1** | WebSocket server for live props. Single process, in-memory state, documented by Laravel Go as local-only (ADR-001 section 8) |

The reference layout (D-35) is **one pod, one replica, strategy `Recreate`**: an init container
runs migrate, then web, worker and reverb run as containers of the same pod, plus an optional TLS
proxy. Reasons: Reverb cannot run twice; with one user and a handful of agents there is nothing to
scale; one pod means one version of the schema and code at a time. A deploy therefore has a short
gap (seconds). Consumers retry (lease and heartbeat tolerate it); browsers reconnect and refetch
(D-04).

To scale later: web and worker can run more replicas once sessions, the cache and the queue live
in Postgres. They do only when `SESSION_DRIVER`, `CACHE_STORE` and `QUEUE_CONNECTION` are
`database`, as section 3 sets them (AR-11); left unset, sessions are cookies and the cache is
memory. Reverb cannot without a backplane Laravel Go does not have.
Moving off Reverb (Inertia polling or server-sent events) is the documented escape (ADR-001
section 8).

## 2. Requirements

- A container runtime that can pull a public image from GitHub Container Registry. Images are
  multi-arch (linux/amd64, linux/arm64) and signed (section 6).
- PostgreSQL (17 on the reference deploy, tested in CI against 18, W1-14a; `SKIP LOCKED` and JSONB are required). One database and
  one login role that owns it. Ergon migrates its own schema.
- TLS in front of web and reverb. MCP clients send bearer tokens; do not serve them over plain
  HTTP beyond localhost.
- No other services: no Redis, no object store, no mail server. **All durable state is in
  Postgres** (D-36), so backing up Postgres backs up Ergon.

## 3. Configuration

Configuration is environment variables ("settings" are the audited values in the database, 01
section 10). The names below follow Laravel Go v0.3.0.
`01-architecture.md` section 10 is the final list (AR-11); this table gives what a deploy sets and
which process needs it, and leaves out the ones whose default is right.

| Variable | Needed by | Secret | Notes |
|---|---|---|---|
| `APP_KEY` | web, worker | yes | `base64:` + 32 random bytes. Changing it ends every session |
| `APP_URL` | all | no | `https://ergon.example.com`. Laravel Go answers 400 to any other Host by default, so clients must use this name, not an address |
| `SERVER_HOST`, `SERVER_PORT` | web | no | The web listener. The default listens on the loopback only, so set the host for the pod |
| `DATABASE_URL` | migrate, web, worker | yes | One role; the app needs no superuser |
| `SESSION_DRIVER=database` | web | no | The database keeps sessions revocable and in the one backup. Unset or `cookie` is read as `database` (W2-18c) |
| `CACHE_STORE=database` | web, worker | no | Unset means memory; the worker's restart signal goes through the cache and must be shared |
| `QUEUE_CONNECTION=database` | web, worker | no | The default once a database is set; stated so that it cannot change silently |
| `BROADCAST_CONNECTION=reverb` | web, worker | no | With `log` or `discard` every private channel subscription is refused (ADR-001 section 8) |
| `REVERB_APP_ID`, `REVERB_APP_KEY`, `REVERB_APP_SECRET` | web, worker, reverb | secret only | The key is public (browsers see it); the secret signs publishes and channel auth |
| `REVERB_SERVER_HOST`, `REVERB_SERVER_PORT` | reverb | no | Where Reverb listens. Must differ from web's port when both share a pod |
| `REVERB_HOST`, `REVERB_PORT`, `REVERB_SCHEME` | web, worker | no | Where publishers reach Reverb (the pod's loopback). The reverb container itself reads `REVERB_SERVER_HOST` and `REVERB_SERVER_PORT`; the browser takes the key and the address from the page (W1-17b), so it needs none |
| `LOG_FORMAT=json` | all | no | One JSON object per line on stderr (the default is text) |
| `ERGON_APPROVAL_PASSKEY` (Ergon's own) | all | no | `on` or `off` (the default, also when empty). On: approvals and risky answers need the owner's passkey (3.1). Any other value, or `on` with an `APP_URL` that browsers make no passkey for (no https, or a bare address), stops the start. It is an environment variable and not a setting in the database, because an admin token can change those |
| `METRICS_ADDR` (Ergon's own) | web, worker | no | Separate listener for `/metrics`, never routed publicly (section 7); one address per process (W1-16c) |

Reverb itself runs with a ping interval of 30 seconds, shorter than every proxy's idle timeout on
the path, and client events `none`: the socket carries only subscriptions and pings (ping: RT-13;
client events: `06-realtime.md` section 3, D-04). The settings are `REVERB_APP_PING_INTERVAL=30` and `REVERB_APP_ACCEPT_CLIENT_EVENTS_FROM=none`, set on the reverb container (W1-14d) and running on the reference cluster. From W2-18 the application also sets client events to none in code (W2-18d), so the variable can no longer open them.

Agent and owner tokens are not configuration: they are issued through Ergon and stored hashed in
Postgres (`04-api.md`). The first owner token comes from a one-off command of the binary,
`ergon credential:owner-token`, which prints it once (decision W2-14e). Phase 1's one environment
bearer is gone (W2-20): every bearer is a credential. The deploy smoke signs in with its own, a
read-only credential of the `smoke` actor (W2-19b). The owner's dashboard sign-in comes from another one-off command,
`ergon user:owner-login <email>`, which reads the password from stdin (a hidden prompt, or the
first line of a pipe: `kubectl exec -i … -- ergon user:owner-login <email> < file`), never from
the arguments; run again, it replaces the owner's login and ends its sessions (decision W2-18e).
The image puts `/app` (the binary's directory) on `PATH`, so `ergon` runs by name in `kubectl exec`.
Only `serve` and `queue:work` bind `METRICS_ADDR`; a console command run beside them does not.

### 3.1 The owner's passkey for risky approvals: on and off

What it does and what it does not stop: `02-domain-model.md` 11.1. **Whoever administers the cluster can
get round it, so take cluster admin from workers first.**

On:

1. Deploy a release that has it, with the setting off.
2. Stop every program that can drive the owner's browser. Run `ergon passkey:enrol` in the web container;
   it prints a code that is good once, for 10 minutes.
3. In the owner's browser open `/passkeys`, give the code and a name, and touch the sensor. Do the same
   on a second device, so that a lost one locks nobody out.
4. `ergon passkey:list` must show those keys and no other. If it shows another, `ergon passkey:remove <id>`.
5. Set `ERGON_APPROVAL_PASSKEY=on` on every Ergon container and roll out.
   Before that, list the open tasks with `requires_approval` and no `approved_at` that are ready, claimed, in
   progress, waiting or in review, and take each back with `task.unready` (from review, after
   `review.request_changes`). Left alone, one held by a worker who waits on an answer goes on without an
   approval, and one that comes back to ready is claimed by nobody and not shown as waiting for approval.
6. Approvals given before this stay valid. Go through the `task.decide_approval` events of the
   tasks still open, and close or change every task whose approval the owner does not remember.
7. Check: approve a harmless task in Waiting on me (the device asks), and send the same call with a
   token (403).

Off: set it to `off` (or remove it) and roll out. Passkeys stay registered; nothing else changes.

A lost device: `ergon passkey:remove <id>`, then steps 2 to 4 with the new one. With the setting on
and no key left, approvals wait until one is enrolled; workers go on with everything else.

## 4. Routing

One public name serves everything. The TLS proxy routes by path:

| Path | To | Notes |
|---|---|---|
| `/app/` (Pusher protocol socket; path confirmed by risk checks A2 and R5) | reverb | WebSocket upgrade; no read timeout on this route |
| everything else | web | Pages, `/api`, `/mcp`, `/broadcasting/auth`, `/up` |

Reverb's publish API (`/apps/...`) is called by web and worker over the pod's loopback; do not
route it from outside. web trusts the proxy's `X-Forwarded-*` headers from loopback only, so its redirects keep
`https` (W1-17a); a proxy elsewhere must be added to that list. The browser takes the Reverb key from
the page and reaches the socket at the page's own origin (W1-17b), so the image needs no build-time
Reverb settings. Health: `/up` on web (startup, readiness and liveness probes). Reverb gets
a TCP probe on its port.

## 5. Deploying on Kubernetes: checklist

A generic version of the checklist we use; our cluster's answers are kept privately.

1. **Namespace** with Pod Security `restricted`. All containers: non-root, read-only root
   filesystem, `emptyDir` for `/tmp` and the framework's storage directory, no service-account
   token.
2. **Quota.** Size requests and limits for one pod plus, during `Recreate`, nothing else. Measured
   in phase 1 (W1-17d) and kept: requests web 50m/128Mi, worker 20m/64Mi, reverb 20m/64Mi, proxy 10m/32Mi;
   limits web 1 CPU/512Mi, worker and reverb 500m/256Mi, proxy 500m/128Mi.
   Uploads stream in chunks, so a 25 MB file does not need more web memory (`01-architecture.md`
   section 8; confirmed by check B3, W1-08d and W1-17d).
3. **Database.** Create the database and role; put the connection string in a Secret. Take
   continuous WAL archiving plus a daily base backup (section 8).
4. **Secrets**: the app key, database URL and Reverb secret, created out of band from stdin,
   never on a command line and never in git.
5. **Service**: a LoadBalancer or Ingress for the TLS proxy only. Do not expose the metrics port.
6. **NetworkPolicy**: inbound to the proxy port from clients; to the metrics port from the
   metrics collector only. Outbound to Postgres. Ergon needs no other egress.
7. **Image pin** by digest (`ghcr.io/<owner>/ergon:<version>@sha256:...`), the same digest in
   every container. Never `latest`.
8. **Probes** as in section 4.
9. **Alerts** from section 7, and the runbook in section 10.
10. **Verify** with the deploy smoke (TS-15) and the stability window (section 9).

## 6. Releases and how they reach a cluster

A release is made only by the release workflow (`09-repo-guard-rails.md`, D-28): release-please
tags `vX.Y.Z`; GoReleaser builds binaries and the image; the image is pushed to GHCR with an SBOM,
a keyless cosign signature and SLSA provenance, all bound to the release workflow's identity.

**Verify before you run it** (the flags the cluster's poller runs, W1-15b and W1-15c; the signer is the
exact release tag's workflow, not any tag):

```bash
IDENTITY=https://github.com/<owner>/ergon/.github/workflows/release.yml@refs/tags/v<version>
ISSUER=https://token.actions.githubusercontent.com
cosign verify ghcr.io/<owner>/ergon@sha256:<digest> \
  --certificate-identity "$IDENTITY" --certificate-oidc-issuer "$ISSUER"
cosign verify-attestation --type slsaprovenance1 ghcr.io/<owner>/ergon@sha256:<digest> \
  --certificate-identity "$IDENTITY" --certificate-oidc-issuer "$ISSUER"
```

`gh attestation verify oci://ghcr.io/<owner>/ergon@sha256:<digest> --repo <owner>/ergon` checks the same
provenance, but needs a GitHub login, which the poller does not have.

**Getting a release onto a private network** (D-33). GitHub cannot reach a cluster on a home or
office LAN, and a GitOps repo on that LAN is not visible to GitHub. So the cluster side pulls:

| Route | How | Verdict |
|---|---|---|
| A. GitOps from the public repo | CI writes rendered manifests to a `deploy` branch; Argo CD watches it | Not for Ergon: the manifests would carry your names, addresses and secret names into a public repo |
| B. Mirror and rebuild on the LAN | Mirror the repo into an internal forge; its CI builds and deploys | Not recommended: the image you run is not the signed release, so provenance and the SBOM no longer describe it |
| C. Image updater controller | An in-cluster controller watches the registry and writes new tags back to the GitOps repo | Works; adds a platform component with git write access. Fine if you already run one |
| **D. Pin poller (recommended)** | A scheduled job on the LAN checks for a new stable release, verifies signature and provenance, and commits the **digest** to the GitOps repo; GitOps rolls it out | Outbound only; deploys exactly the signed artifact; the pin is a reviewed, revertable git commit |

The pin poller, step by step:
1. Every 15 minutes, ask GitHub for the latest release (one conditional request with an ETag; a
   token with no permissions raises the rate limit). Skip drafts and pre-releases.
2. If its version is newer than the pinned one, resolve the image digest and run both
   verifications above. Any failure: stop and notify; never pin.
3. Commit `<version>@sha256:<digest>` to the one pin file, with a narrowly scoped credential that
   may change only that file.
4. Wait for the rollout, run the deploy smoke (TS-15), then watch the stability window
   (section 9). Notify on failure.

**As built (W1-15).** `deploy/` holds the poller and the checks; `deploy/README.md` says how to run
them. The reference deploy runs them as a CronJob in the app's namespace (W1-15a):
`ergon_deploy.py check` asks for the latest release (ETag kept between runs), refuses drafts,
pre-releases and notes without exactly one image digest; `verify.sh` runs `cosign verify` and
`cosign verify-attestation --type slsaprovenance1`, both bound to the exact signer
`.github/workflows/release.yml@refs/tags/v<version>` (W1-15b, W1-15c); `ergon_deploy.py apply`
pins, waits for the cluster to run the digest, runs the smoke and the window, and on failure
puts the previous pin back. A refused version is reported once (W1-15f). A release whose notes
name no image digest yet is not refused in its first hour (`DIGEST_WAIT_SECONDS`, counted from
`published_at`): the release workflow adds the digest some minutes after it publishes the
release, so until then the poller pins nothing, reports nothing and keeps its ETag, and looks
again on the next run (PW-1a). By hand:
`ergon_deploy.py running-image <digest>` (DOD-P-6: every container of the image, init
containers included, runs the digest, read from the pods' `imageID`), `smoke` and `window`.
A finished pod (phase Succeeded or Failed, as a node shutdown leaves them) counts as no pod: it runs
nothing, and it stays listed for days. One that finishes after the pin still fails the release (ERG-2579).

Every stable release deploys (D-34); pre-releases never do. Rollback is reverting the pin commit
(section 9).

## 7. Observability

- **Logs.** One JSON object per line on stderr from every process, with level, message, request
  id, actor id (never a token), task id where one applies, and trace id. No log files.
- **Metrics** on a separate listener (`METRICS_ADDR`), scraped by the cluster's collector and never
  routed publicly (D-38). Required series (names fixed in phase 1 by W1-16, low cardinality, no ids in
  labels):
  - HTTP requests by surface (`page`, `api`, `mcp`), route pattern and status class; latency histogram.
  - MCP tool calls by tool and outcome.
  - Tasks by status (gauge); claims, lease expiries and heartbeats (counters); oldest heartbeat age.
  - Queue jobs by outcome; jobs waiting. For signal jobs: age when the worker picks one up,
    publishes that failed, and jobs dropped for age (RT-12).
  - Broadcasts published; Reverb up (probe) and connections.
  - Database pool in use and wait time.
  - Attachment bytes stored (gauge), beside the cap `attachments.max_total_bytes` (5 GiB,
    provisional; AR-09).

  **Names (fixed by W1-16).** Each long-running process with `METRICS_ADDR` set (web and worker)
  serves its own series in the Prometheus text format; the collector adds the process (container)
  label. "Phase 4" names are fixed now and exported once the attempts table that feeds them
  exists (W4-01).

  | Series | Type | Labels | From |
  |---|---|---|---|
  | `ergon_http_requests_total` | counter | `surface` (page, api, mcp), `route` (pattern, or `unmatched`), `status_class` | web |
  | `ergon_http_request_duration_seconds` | histogram | `surface` | web |
  | `ergon_mcp_tool_calls_total` | counter | `tool` (catalogue names, else `unknown`), `outcome` (ok, refused, error) | web |
  | `ergon_queue_jobs_total` | counter | `job`, `outcome` (succeeded, released, deleted, debounced, missing_models, retrying, failed) | worker |
  | `ergon_queue_jobs_waiting`, `ergon_queue_oldest_waiting_seconds` | gauge | none | web, worker (read at scrape) |
  | `ergon_signal_pickup_age_seconds` | histogram | none | worker |
  | `ergon_signal_publish_failures_total`, `ergon_signals_dropped_total` | counter | none | worker |
  | `ergon_broadcasts_published_total` | counter | none | worker |
  | `ergon_reverb_up` | gauge | none | web, worker (a connection to the publishers' Reverb address at scrape) |
  | `ergon_db_pool_in_use`, `ergon_db_pool_open` | gauge | none | web, worker |
  | `ergon_db_pool_wait_seconds_total` | counter | none | web, worker |
  | `ergon_tasks` | gauge | `status` (every status, 0 when none) | web, worker (read at scrape; W4-03) |
  | `ergon_claims_total`, `ergon_heartbeats_total` | counter | none | web, worker (read at scrape from the attempts table; W4-18a) |
  | `ergon_lease_expiries_total` | counter | `lane_state` (lane_live, lane_quiet) | web (the sweep counts each lease it ends; both states exported at 0; W4-18b) |
  | `ergon_oldest_heartbeat_age_seconds` | gauge | none | web, worker (read at scrape: open attempts holding a lease, 0 when none; W4-18a) |
  | `ergon_attachment_bytes`, `ergon_attachment_cap_bytes` | gauge | none | web, worker (read at scrape; W4-03) |

  Reverb connections have no series: the framework's Reverb server exposes no count (W1-16g).
- **Traces.** Laravel Go's tracing and Ergon's own core spans (ADR-001 section 12, watch item) export
  over OTLP when an endpoint is configured; off by default. Without a trace store, the trace id in
  every log line is the join key.
- **Alert rules** (symptoms per app; cluster-wide rules cover restarts and crash loops):

| Alert | Condition (provisional) | Severity |
|---|---|---|
| Ergon down | `/up` failing or the scrape target missing for 5 min | critical |
| Error log burst | more than 5 error lines in 10 min | warning |
| Server errors | 5xx above 2% of requests over 10 min | warning |
| Queue failing | failed jobs in 15 min, or jobs waiting older than 5 min | warning |
| Signals late | any signal job dropped for age in 10 min, or the oldest waiting signal job older than 30 s for 5 min (live updates lag or stop; pages still work) (FX-32) | warning |
| Reverb down | Reverb probe failing for 5 min (pages still work; live updates stop) | warning |
| Leases expiring | more than 3 lease expiries in 30 min **while their lane is alive**: the sweep labels each expiry `lane_live` when another attempt in the same lane heartbeated within `lease.late_after_seconds` before it, else `lane_quiet`, and only `lane_live` counts (agents dying, or Ergon slow to answer heartbeats) (FX-30) | warning |
| Attachments near cap | attachment bytes above 80% of `attachments.max_total_bytes` (FX-31) | warning |
| Database backup stale | no successful base backup in 26 h | critical |

Stuck **tasks** are board data (Observer stories), not alerts; the lease alert watches the system,
not the work.

Why the lease alert counts only `lane_live` expiries (FX-30): when the only consumer machine sleeps,
all its heartbeats stop together, so its leases expire a lease length later with the lane quiet,
and revive when it wakes (CL-10, `08-conductor-integration.md` section 11). That is normal and
costs nothing. An agent that dies while its lane-mates keep heartbeating is the case worth a
look. One label with two values keeps the series cheap, and the alert needs no join. The cost: a
lane with a single consumer that dies does not alert; its task shows as stuck on the board.

## 8. Backup and restore

- **What:** Postgres only (D-36). Continuous WAL archiving plus a daily base backup gives
  the means for point-in-time recovery; target RPO 5 minutes, RTO 1 hour (provisional;
  measured by the daily restore test, by hand on 2026-12-24 and on schedule on 2026-12-25, for the
  newest backup and not a chosen time).
- **Retention: 30 days** (provisional, FX-33), and it bounds how long erased content survives.
  Redaction (E-7) deletes an attachment's bytes, and overwrites a field, in the live database at
  once; copies stay in the WAL archive and base backups until retention runs out, then are gone.
  A removed attachment keeps its bytes in the database (`02-domain-model.md` section 9) until it
  is redacted. A restore to a point before a redaction brings the content back: after any
  restore, run again every redaction made after the restore point (the replaced instance's audit
  log lists them, if it is readable).
- **Restore drill:** the cluster's daily restore test (owner, ERG-2063). It recovers a scratch
  Postgres from the newest backup and archived changes, compares task, comment and audit-event
  counts with production, fails when one is outside its limit, and deletes the scratch cluster. The
  drill behind a release is recorded in the deployment record: date, restore point, elapsed time
  (RTO) and data gap (RPO). A drill that was not recorded did not happen.
- **What the drill does not prove:** that the current image starts on the restored data, or a
  restore to a chosen time.
- **A restore by hand**, for a real loss or to prove those two:
  1. Recover a scratch Postgres from the backups to a chosen time (point-in-time).
  2. Dump the Ergon database from it and load it into a scratch database.
  3. Start the current image against the scratch database with a scratch `APP_URL`; run the deploy
     smoke (TS-15) read-only and compare task, comment and audit-event counts with production at
     that time.

## 9. After a deploy: stability window and rollback

**Stability window (DOD-R-8, D-37): 15 minutes.** Pass when, for the whole window:
- `/up` is green and the pod has not restarted;
- no log line of an error kind not seen in the 24 hours before the deploy;
- the 5xx rate stays under the alert threshold;
- once each: an agent token pulls, claims and completes a smoke task through MCP; the Observer list
  page (the List, `/tasks`, behind sign-in; W5-12b) loads and a change made through REST reaches it live (or after a reload if Reverb is down,
  which fails the window).

The smoke task runs when the poller has an agent credential (`SMOKE_AGENT_TOKEN_FILE`, W4-16): create, claim and finish over MCP, once per window.

The live list update and the 5xx rate are read from the app's metrics listeners (W5-12b, W5-12c):
after the smoke task a broadcast must be published within 10 s with the socket server up and no
signal failed or dropped, and 5xx answers over the window stay at or under 2%. Without the agent
credential the live check is skipped and the poller's report says so. The first
window fails on any error line, since no earlier window has recorded the error kinds.

**Rollback (DOD-R-9).** Revert the pin to the previous digest. The poller does this itself when
the rollout, the smoke or the window fails, and refuses that version from then on. This is safe when the release notes
say the previous image runs against the migrated schema (migrations are additive by default,
`03-definition-of-done.md`). When a release says it cannot, roll forward with a fix, or restore the
database to the point before the deploy (section 8, "A restore by hand": not yet proven) and accept
losing the changes made since.

## 10. Runbook outline

| Symptom | First checks |
|---|---|
| Ergon down | Pod status and events; last log lines of web; did migrate fail (init container log)?; database reachable? |
| Agents report 401 | Token revoked or expired? Clock skew? Was `APP_KEY` changed (sessions only, not tokens)? |
| Board does not update live | Reverb container up? Browser console socket errors? Worker running? `BROADCAST_CONNECTION` set? |
| Leases expiring | Are agents alive? Ergon latency? Database waits? (Expiries from a sleeping consumer machine are `lane_quiet` and do not alert) |
| Signals late | Worker running? Queue polling interval? Reverb up? |
| Attachments near cap | Which tasks hold the most bytes? Raise the cap by setting, or redact what should not be there |
| 400 on every request | Client used an address or another name; use `APP_URL`'s host |
| Migrate failed | Read the init container log; fix forward or roll back the pin (section 9); never edit the schema by hand |
| Restore needed | Section 8, "A restore by hand", steps 1 to 3 against production instead of scratch, with the owner's go-ahead |

Section 10.1 holds a full entry for every row above except "Restore needed", which is section 8: the restore drill recovers the newest backup daily; a restore to a chosen time and a start of the image on restored data have not been run (ERG-2063). Each entry ends with the date it was run, on a scratch instance with the failure induced (W7-06).

### 10.1 First runbook entries (W1-16)

Each alert of section 7 that phase 1 can fire, with what to check first. The rule tests that make
each one fire are kept with the deployment's evidence.

- **Ergon down** (critical). The web process's metrics target is down or gone, or web is not
  Ready. Check the pod's status and events; the `migrate` init container's log (a failed
  migration keeps the pod from starting: fix forward or roll the pin back, section 9); the web
  container's last JSON lines; that the database answers. `/up` answers on any Host, so a green
  `/up` does not clear the pod: see "400 on every request". *Run 2026-12-15 (W7-06):* web stopped; `/up` and
  the web metrics port refused the connection (curl 000); worker kept serving its own metrics;
  web back, `/up` 200.
- **Error log burst.** More than 5 `"level":"error"` lines in 10 minutes. Read the lines: each
  carries `request_id` (also the `X-Request-Id` the caller saw) and, after the bearer check,
  `context.actor_id`. One cause repeating is usually the database or Reverb; a REST or MCP
  internal error names the operation's path.
- **Server errors.** 5xx above 2% of answers over 10 minutes. Split
  `ergon_http_requests_total{status_class="5xx"}` by `surface` and `route`, then read the error
  lines of those requests.
- **Queue failing.** A job failed for good in 15 minutes, or a ready job has waited more than
  5 minutes. A failed `ergon.signal.publish` with `ergon_reverb_up` at 0 is Reverb; jobs waiting
  with no failures mean the worker is stopped or stuck: check its container and its last lines.
  Signals are one try (RT-12): nothing to replay; pages resync. *Run 2026-12-15 (W7-06):* Reverb
  stopped and one task created: the worker logged `broadcast: publishing to Reverb failed: dial tcp ...: connection refused`
  (`job` `ergon.signal.publish`, level error), `ergon_signal_publish_failures_total` and the
  `failed` outcome of `ergon_queue_jobs_total` rose by one, `ergon_reverb_up` read 0; after Reverb
  started again it read 1.
- **Socket server down.** `ergon_reverb_up` at 0 for 5 minutes: the reverb container is down or
  not listening on the publishers' address. Pages work; live updates stop until it is back.
- **Signals late** (W4-03). A signal job was dropped for age in 10 minutes, or one was picked up
  older than 30 s in 5 minutes. Live updates lag or stop; pages work. Is the worker running and
  picking up (`ergon_queue_oldest_waiting_seconds`)? Is `ergon_reverb_up` 1? Many jobs at once
  (`ergon_queue_jobs_waiting`) points at a burst of writes or a slow database (pool wait).
- **Attachments near cap** (W4-03). Stored file bytes (`ergon_attachment_bytes`, removed files
  included: their chunks stay) above 80% of `attachments.max_total_bytes`
  (`ergon_attachment_cap_bytes`). At the cap uploads are refused with `limit_exceeded`. Find
  the tasks holding the most bytes (`attachment.list` per task); raise the cap by setting, or redact what should not be there.
  *Run 2026-12-15 (W7-06):* cap set to 1000 bytes, a 905-byte file stored: `ergon_attachment_bytes` 905 beside
  `ergon_attachment_cap_bytes` 1000 (90%, above the 80% line); a second 300-byte upload got 422
  `limit_exceeded` with `limit` `attachments.max_total_bytes` and `max` 1000.
- **Database backup stale** (critical). No successful base backup in 26 hours. This is the
  database cluster's own backup alert: check the backup tool's last run and the object store,
  then section 8.

- **Signals late** (W4-03), second run. With the worker stopped and one task created, the web
  metrics showed `ergon_queue_jobs_waiting` 2 and `ergon_queue_oldest_waiting_seconds` 7.4 and growing,
  with `ergon_reverb_up` 1 and no failed job: the signature of a stopped worker, not of Reverb.
  Worker started again: both fell to 0. *Run 2026-12-15 (W7-06).*
- **Agents report 401.** The answer says why in `detail`, so read it before anything else
  (`application/problem+json`, `code` `unauthenticated`, header `Www-Authenticate: Bearer`):

  | `detail` | Meaning | Fix |
  |---|---|---|
  | `The bearer token was revoked.` | `credential.revoke` ran | Issue a new credential (`credential.issue`, admin); the old secret never works again |
  | `The bearer token is not an Ergon token.` | Not a token this instance issued: truncated, wrong environment, a stale value in the worker's file | Re-read the token from where the agent stores it; compare its `prefix` with `credential.list` |
  | `Send a bearer token in the Authorization header.` | No `Authorization: Bearer` header reached the app: a proxy dropped it, or the client sent none | Check the client's config and the proxy's header rules |

  Expiry shows the same way (the credential carries `expires_at`; `credential.list` shows it). Changing
  `APP_KEY` does **not** cause this: it ends dashboard sessions only, tokens are hashed in Postgres.
  Clock skew matters only against `expires_at`. Unauthenticated calls are rate limited per address
  (`Ratelimit: "unauthenticated";q=60;w=60`), so a looping agent soon sees 429 beside the 401. A 401 writes
  no log line (the `--quiet` serve prints errors and lifecycle lines only): find it by `X-Request-Id` in the
  caller's log, and by `credential.list` (`revoked_at`, `revoke_reason`, `last_used_at`).
  *Run 2026-12-15 (W7-06):* an agent credential issued, used (200), revoked, used again: 401 `The bearer token was revoked.`
  A garbage bearer gave `is not an Ergon token`, no header gave `Send a bearer token`.
- **Board does not update live.** Pages load and are correct after a reload; changes only appear
  on reload. Check in this order. (1) `ergon_reverb_up` on web and worker: 0 means the reverb container is
  down or not listening on the publishers' address (`REVERB_HOST`, `REVERB_PORT`). (2) The worker: web
  `ergon_queue_jobs_waiting` above 0 and `ergon_queue_oldest_waiting_seconds` growing means the worker is
  stopped (see Signals late); the worker's last error lines name a failed publish. (3)
  `BROADCAST_CONNECTION=reverb` on web and worker (with `log` or `discard` every private channel
  subscription is refused). (4) The browser console for socket errors on the instance's name (TLS proxy
  or idle timeout; Reverb pings every 30 s). The page's "not live" banner and the 30-second refetch
  cover a short gap. *Run 2026-12-15 (W7-06):* Reverb stopped: `ergon_reverb_up` 0, worker log as in Queue
  failing, pages and REST unaffected; Reverb started: 1. Worker stopped: see the second Signals late run.
- **Leases expiring** (W4-18). The alert counts `lane_live` expiries only. Read the attempt
  (`attempt.get`): `lease_state` `expired`, then after the sweep `state` `ended`, `outcome` `expired`,
  `ended_by` `system`; its task goes back to `ready` with `status_reason` `lease_expired` (history shows
  `request_id` `lease-sweep`). The web log has an info line `attempt: lease expired` with `task_id`,
  `attempt_id`, `lane`, `lane_state`. Then ask: is the agent alive (its worker tab, session), did its
  heartbeats fail (a 401 above, or 5xx), is Ergon slow (`ergon_http_request_duration_seconds`, database pool wait)?
  Two things that look like a missing expiry: the sweep runs every 30 s, and the core ends nothing for one
  heartbeat interval (300 s) after web starts, so after a restart attempts show `lease_state` `expired`
  but stay `running` for up to about 5 minutes (S-11 criterion 3). `ergon_oldest_heartbeat_age_seconds`
  climbing with no expiry has that cause first. A sleeping consumer machine gives `lane_quiet`, which
  does not alert. *Run 2026-12-15 (W7-06):* lease set to 8 s, two attempts claimed in lane `scratch`, one
  heartbeated every 4 s, the other left silent: 5 minutes after web started the sweep ended the silent
  one (`ended_by` `system`, `outcome` `expired`), `ergon_lease_expiries_total{lane_state="lane_live"}` went
  0 to 1, the task returned to `ready`, the heartbeating attempt stayed live. One expiry does not
  reach the alert's threshold of more than 3 in 30 minutes; the rule itself is tested (W4-18).
- **400 on every request.** Laravel Go answers 400 to any Host other than `APP_URL`'s. The 400 is
  an HTML page ("400 Bad Request", no JSON problem body) on every route, REST included, so an
  agent's client sees an unreadable error. **`/up` still answers 200** on any Host, so the pod stays
  Ready and the Ergon-down alert stays silent: do not read a green `/up` as healthy. Check: does the
  client use `APP_URL`'s host exactly (name and port, no bare address, no internal service name)? Did
  `APP_URL` change or the proxy rewrite `Host`? Fix the client, or set `APP_URL` to the public name and
  restart. The metrics listener is separate and is unaffected. *Run 2026-12-15 (W7-06):* the same
  request with the right Host gave 200, with `Host: localhost:18107` (not `APP_URL`'s) gave 400 HTML;
  `/up` gave 200 on both.
- **Migrate failed.** The init container exits non-zero and the pod never starts (new code does
  not serve). Its log names the migration: `migration \`<name>\` failed: <database error> (SQL: ...)`
  followed by the statement; a database that cannot be reached prints only the connection error.
  Each migration runs in its own transaction: earlier ones stay recorded in `migrations`, the failed one
  leaves nothing, and a re-run fails the same way. Decide: a conflict with objects that should not be
  there (restored into the wrong database, a hand edit) or a lock or statement timeout (the migrations
  set `lock_timeout` 5 s, `statement_timeout` 60 s; retry in a quiet moment). Fix forward with a corrected
  release, or roll the pin back (section 9; only safe when the release notes say the previous image
  runs against the schema now in place). Never edit the schema by hand. *Run 2026-12-15 (W7-06):* a
  database with a stray `tasks` table: `ergon migrate --force` exit 1 at `store_0003_tasks` with
  `relation "tasks" already exists (SQLSTATE 42P07)`, five earlier migrations kept, the same error on re-run.
  An unreachable database printed `failed to connect to ...: connection refused`.
