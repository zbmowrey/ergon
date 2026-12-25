#!/usr/bin/env python3
"""Ergon's deploy route for a cluster on a private network (docs/10-hosting-and-deploy.md, 6 and 9).

A scheduled job runs three steps in one pod:
  check          ask GitHub for the latest release; when it is a newer stable release, write the
                 image reference and the signer identity that verify.sh must check (10#6 steps 1-2)
  verify.sh      cosign: the image's signature and its SLSA build provenance (10#6 step 2)
  apply          only when both verified: pin <version>@<digest> in the pin file, wait until the
                 cluster runs that digest, run the deploy smoke and the stability window; on any
                 failure put the previous pin back (10#6 steps 3-4, 10#9)
By hand:
  running-image  the running image is the released one, read from the cluster (DOD-P-6)
  smoke          the deploy smoke in its skeleton form (TS-15)
  window         the stability window (DOD-R-8)

Standard library only. Configuration comes from the environment (see deploy/README.md); nothing
about one network is written here.
"""

from __future__ import annotations

import base64
import json
import os
import re
import ssl
import sys
import time
import urllib.error
import urllib.request
from dataclasses import dataclass, field
from datetime import datetime
from pathlib import Path
from typing import Callable, Protocol

DIGEST_RE = r"sha256:[0-9a-f]{64}"
STABLE_RE = re.compile(r"^v?(\d+)\.(\d+)\.(\d+)$")
SA_DIR = Path("/var/run/secrets/kubernetes.io/serviceaccount")
DEFAULT_ISSUER = "https://token.actions.githubusercontent.com"


class DeployError(Exception):
    """A step that cannot go on; the message is reported as it is."""


# ---------------------------------------------------------------------------------------------
# Versions, release notes and the pin file


def stable_version(tag: str) -> tuple[int, int, int] | None:
    """(major, minor, patch) for a stable tag such as v1.2.3; None for anything else."""
    m = STABLE_RE.match(tag.strip())
    return (int(m.group(1)), int(m.group(2)), int(m.group(3))) if m else None


@dataclass(frozen=True)
class Pin:
    version: str  # "0.1.0"
    digest: str  # "sha256:..."


def _pin_line_re(image: str) -> re.Pattern[str]:
    return re.compile(
        r"^(?P<lead>\s*(?:-\s+)?image:\s*)" + re.escape(image)
        + r"(?::(?P<version>[^@\s\"']+))?@(?P<digest>" + DIGEST_RE + r")\s*$"
    )


def read_pin(text: str, image: str) -> Pin:
    """The one pin of image in the pin file. Every line naming the image must carry the same
    version and digest (all of the pod's containers run one digest)."""
    line_re = _pin_line_re(image)
    pins = set()
    for line in text.splitlines():
        m = line_re.match(line)
        if m:
            pins.add(Pin(m.group("version") or "", m.group("digest")))
    if not pins:
        raise DeployError(f"the pin file names no {image}@sha256 image")
    if len(pins) > 1:
        found = ", ".join(sorted(f"{p.version}@{p.digest[:19]}" for p in pins))
        raise DeployError(f"the pin file names {image} with different pins: {found}")
    return pins.pop()


def write_pin(text: str, image: str, pin: Pin) -> str:
    """text with every pin line of image set to image:version@digest; the rest unchanged."""
    line_re = _pin_line_re(image)
    out = []
    for line in text.splitlines(keepends=True):
        m = line_re.match(line.rstrip("\r\n"))
        if m:
            end = line[len(line.rstrip("\r\n")):]
            line = f"{m.group('lead')}{image}:{pin.version}@{pin.digest}{end}"
        out.append(line)
    return "".join(out)


@dataclass(frozen=True)
class Decision:
    """What check concluded. kind: none (nothing new), skip (already refused and reported),
    wait (the release is fresh and its notes do not name the image yet: look again next run),
    refuse (report, pin nothing), candidate (verify, then pin)."""

    kind: str
    reason: str = ""
    pin: Pin | None = None


def release_age(release: dict, now: float) -> float | None:
    """Seconds since the release was published; None when it does not say when (or not readably)."""
    try:
        return now - datetime.fromisoformat(str(release.get("published_at") or "").replace("Z", "+00:00")).timestamp()
    except ValueError:
        return None


def decide(release: dict | None, image: str, pinned: Pin, refused: list[str],
           now: float = 0, digest_wait: int = 0) -> Decision:
    """10#6 steps 1-2 up to the verification: is there a newer stable release to verify?
    The release workflow writes the image digest into the notes some minutes after it publishes
    the release, so notes with no digest are "not ready" until the release is digest_wait seconds
    old (by now, in epoch seconds) and refused only after that. A release that does not say when
    it was published gets no wait."""
    if release is None:
        return Decision("none", "no change since the last look")
    tag = str(release.get("tag_name", ""))
    version = tag.removeprefix("v")
    if version in refused:
        return Decision("skip", f"{tag} was refused before")
    if release.get("draft") or release.get("prerelease"):
        return Decision("refuse", f"{tag} is a pre-release or a draft: pre-releases never deploy (D-34)", Pin(version, ""))
    new = stable_version(tag)
    if new is None:
        return Decision("refuse", f"{tag!r} is not a stable version tag vX.Y.Z", Pin(version, ""))
    old = stable_version(pinned.version)
    if old is not None and new <= old:
        return Decision("none", f"{tag} is not newer than the pinned {pinned.version}")
    digests = set(re.findall(re.escape(image) + "@(" + DIGEST_RE + ")", str(release.get("body") or "")))
    age = release_age(release, now)
    if not digests and age is not None and age < digest_wait:
        return Decision("wait", f"{tag}: published {max(0, int(age)) // 60} min ago and the release notes do not name the "
                                f"image digest yet; looking again next run (refused after {digest_wait // 60} min)")
    if len(digests) != 1:
        return Decision("refuse", f"{tag}: the release notes name {len(digests)} image digests for {image}, not one", Pin(version, ""))
    return Decision("candidate", f"{tag} is newer than {pinned.version or 'the pin'}", Pin(version, digests.pop()))


def signer_identity(repo: str, version: str) -> str:
    """The only certificate identity a release image may carry: the release workflow at its tag."""
    return f"https://github.com/{repo}/.github/workflows/release.yml@refs/tags/v{version}"


# ---------------------------------------------------------------------------------------------
# HTTP


@dataclass
class Response:
    status: int
    headers: dict[str, str]
    body: bytes

    def json(self) -> dict:
        return json.loads(self.body or b"null")


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args: object, **kw: object) -> None:  # type: ignore[override]
        return None  # the 3xx comes back as an HTTPError with its Location


def http(method: str, url: str, headers: dict[str, str] | None = None, body: bytes | None = None,
         timeout: float = 20, context: ssl.SSLContext | None = None, follow: bool = True) -> Response:
    req = urllib.request.Request(url, data=body, method=method, headers=headers or {})
    handlers: list[urllib.request.BaseHandler] = [urllib.request.HTTPSHandler(context=context)]
    if not follow:
        handlers.append(_NoRedirect())
    try:
        with urllib.request.build_opener(*handlers).open(req, timeout=timeout) as r:  # noqa: S310
            return Response(r.status, {k.lower(): v for k, v in r.headers.items()}, r.read())
    except urllib.error.HTTPError as e:
        return Response(e.code, {k.lower(): v for k, v in e.headers.items()}, e.read())
    except (urllib.error.URLError, OSError) as e:
        return Response(0, {}, str(e).encode())


# ---------------------------------------------------------------------------------------------
# Where things are: the release source, the pin file, the cluster, the state, the report


class PinStore(Protocol):
    def read(self) -> tuple[str, str]: ...  # (text, revision)
    def write(self, text: str, revision: str, message: str) -> str: ...  # new revision


class ForgejoPinStore:
    """The pin file in a Forgejo or Gitea repository, through the contents API. The token may
    change only this file (a branch rule's unprotected file pattern)."""

    def __init__(self, api: str, path: str, branch: str, token: str):
        self.url = f"{api.rstrip('/')}/contents/{path}"
        self.branch, self.token = branch, token

    def _headers(self) -> dict[str, str]:
        return {"Authorization": f"token {self.token}", "Content-Type": "application/json", "Accept": "application/json"}

    def read(self) -> tuple[str, str]:
        r = http("GET", f"{self.url}?ref={self.branch}", self._headers())
        if r.status != 200:
            raise DeployError(f"reading the pin file: HTTP {r.status}")
        doc = r.json()
        return base64.b64decode(doc["content"]).decode(), doc["sha"]

    def write(self, text: str, revision: str, message: str) -> str:
        body = json.dumps({"content": base64.b64encode(text.encode()).decode(), "sha": revision,
                           "branch": self.branch, "message": message}).encode()
        r = http("PUT", self.url, self._headers(), body)
        if r.status not in (200, 201):
            raise DeployError(f"writing the pin file: HTTP {r.status}: {r.body[:300].decode(errors='replace')}")
        return str(r.json().get("commit", {}).get("sha", ""))


class FilePinStore:
    """A pin file on disk, for a dry run and for tests."""

    def __init__(self, path: str):
        self.path = Path(path)
        self.commits: list[str] = []

    def read(self) -> tuple[str, str]:
        return self.path.read_text(), str(len(self.commits))

    def write(self, text: str, revision: str, message: str) -> str:
        if revision != str(len(self.commits)):
            raise DeployError("the pin file changed under us")
        self.path.write_text(text)
        self.commits.append(message)
        return str(len(self.commits))


class Cluster(Protocol):
    def pods(self) -> list[dict]: ...
    def log(self, pod: str, container: str, since_seconds: int) -> str: ...


class KubeCluster:
    """Pods of one app, read with the job's service account (get and list pods, get pods/log)."""

    def __init__(self, namespace: str, selector: str, api: str = "https://kubernetes.default.svc"):
        self.base = f"{api}/api/v1/namespaces/{namespace}/pods"
        self.selector = selector
        self.ctx = ssl.create_default_context(cafile=str(SA_DIR / "ca.crt"))

    def _get(self, url: str) -> Response:
        token = (SA_DIR / "token").read_text().strip()
        return http("GET", url, {"Authorization": f"Bearer {token}"}, context=self.ctx)

    def pods(self) -> list[dict]:
        r = self._get(f"{self.base}?labelSelector={urllib.request.quote(self.selector)}")
        if r.status != 200:
            raise DeployError(f"listing pods: HTTP {r.status}")
        return list(r.json().get("items", []))

    def log(self, pod: str, container: str, since_seconds: int) -> str:
        r = self._get(f"{self.base}/{pod}/log?container={container}&sinceSeconds={max(1, since_seconds)}")
        return r.body.decode(errors="replace") if r.status == 200 else ""


class FileCluster:
    """Pods from a file of kubectl get pods -o json, for running-image by hand."""

    def __init__(self, path: str):
        self.path = path

    def pods(self) -> list[dict]:
        raw = sys.stdin.read() if self.path == "-" else Path(self.path).read_text()
        return list(json.loads(raw).get("items", []))

    def log(self, pod: str, container: str, since_seconds: int) -> str:
        return ""


class State(Protocol):
    def load(self) -> dict: ...
    def save(self, data: dict) -> None: ...


class ConfigMapState:
    """The poller's memory (the release ETag, refused versions, known error kinds) in a ConfigMap
    the job creates; Argo CD does not track it."""

    def __init__(self, namespace: str, name: str, api: str = "https://kubernetes.default.svc"):
        self.url = f"{api}/api/v1/namespaces/{namespace}/configmaps"
        self.name, self.namespace = name, namespace
        self.ctx = ssl.create_default_context(cafile=str(SA_DIR / "ca.crt"))

    def _headers(self, ctype: str = "application/json") -> dict[str, str]:
        token = (SA_DIR / "token").read_text().strip()
        return {"Authorization": f"Bearer {token}", "Content-Type": ctype}

    def load(self) -> dict:
        r = http("GET", f"{self.url}/{self.name}", self._headers(), context=self.ctx)
        if r.status == 404:
            return {}
        if r.status != 200:
            raise DeployError(f"reading the state: HTTP {r.status}")
        return json.loads(r.json().get("data", {}).get("state", "{}"))

    def save(self, data: dict) -> None:
        payload = {"data": {"state": json.dumps(data, sort_keys=True)}}
        r = http("PATCH", f"{self.url}/{self.name}", self._headers("application/merge-patch+json"),
                 json.dumps(payload).encode(), context=self.ctx)
        if r.status == 404:
            doc = {"apiVersion": "v1", "kind": "ConfigMap", "metadata": {"name": self.name, "namespace": self.namespace}, **payload}
            r = http("POST", self.url, self._headers(), json.dumps(doc).encode(), context=self.ctx)
        if r.status not in (200, 201):
            raise DeployError(f"saving the state: HTTP {r.status}")


class FileState:
    def __init__(self, path: str):
        self.path = Path(path)

    def load(self) -> dict:
        return json.loads(self.path.read_text()) if self.path.exists() else {}

    def save(self, data: dict) -> None:
        self.path.write_text(json.dumps(data, sort_keys=True))


def make_reporter(webhook: str) -> Callable[[str], None]:
    """Print every report; post it to a Discord-style webhook too when one is set."""

    def report(message: str) -> None:
        print(message, flush=True)
        if webhook:
            http("POST", webhook, {"Content-Type": "application/json"}, json.dumps({"content": message[:1900]}).encode())

    return report


# ---------------------------------------------------------------------------------------------
# The cluster checks


def _repository(ref: str) -> str:
    """ghcr.io/o/ergon for ghcr.io/o/ergon:1.0@sha256:..., ghcr.io/o/ergon@sha256:... or ghcr.io/o/ergon:1.0."""
    ref = ref.split("@", 1)[0]
    head, _, tail = ref.rpartition(":")
    return head if head and "/" not in tail else ref


FINISHED = {"Succeeded", "Failed"}  # pod phases no container comes back from


def live_pods(pods: list[dict]) -> list[dict]:
    """The pods that run or are about to: not being deleted and not finished. A node that shuts down
    or evicts leaves its pods listed as Succeeded or Failed, beside their replacements, until
    something deletes them; no container of theirs runs again."""
    return [p for p in pods if not p.get("metadata", {}).get("deletionTimestamp")
            and p.get("status", {}).get("phase") not in FINISHED]


def finished_pods(pods: list[dict]) -> dict[str, str]:
    """The finished pods that are still listed: name by uid."""
    out = {}
    for p in pods:
        meta = p.get("metadata", {})
        if not meta.get("deletionTimestamp") and p.get("status", {}).get("phase") in FINISHED:
            out[meta.get("uid", meta.get("name", "?"))] = meta.get("name", "?")
    return out


def running_image_problems(pods: list[dict], image: str, digest: str) -> list[str]:
    """Empty when the app's live pods (at least one) run digest in every container of the
    app's image, init containers included, and every container is ready. Read from the pod
    status's imageID, which is what the node pulled, not what a deploy tool says it asked for.
    Containers of other images (the TLS proxy) are checked for readiness only."""
    live = live_pods(pods)
    if not live:
        return ["no pod is running"]
    problems = []
    for p in live:
        name = p.get("metadata", {}).get("name", "?")
        status = p.get("status", {})
        statuses = status.get("initContainerStatuses", []) + status.get("containerStatuses", [])
        if not statuses:
            problems.append(f"{name}: no container status yet")
        # The node reports the pulled reference as imageID (repository@digest); status.image may
        # hold only the image config's id, so the repository is taken from imageID.
        mine = [c for c in statuses if image in {_repository(str(c.get("imageID", ""))), _repository(str(c.get("image", "")))}]
        if statuses and not mine:
            problems.append(f"{name}: no container runs {image}")
        for c in mine:
            image_id = str(c.get("imageID", ""))
            if not image_id.endswith("@" + digest):
                problems.append(f"{name}/{c.get('name')}: runs {image_id or 'nothing yet'}")
        for c in status.get("containerStatuses", []):
            if not c.get("ready"):
                problems.append(f"{name}/{c.get('name')}: not ready")
    return problems


def restarts(pods: list[dict]) -> dict[str, int]:
    """Restart count per live pod uid, all containers summed."""
    out = {}
    for p in live_pods(pods):
        uid = p.get("metadata", {}).get("uid", p.get("metadata", {}).get("name", "?"))
        out[uid] = sum(int(c.get("restartCount", 0)) for c in p.get("status", {}).get("containerStatuses", []))
    return out


ERROR_LEVELS = {"error", "fatal", "panic", "critical"}


def error_kinds(log: str) -> set[str]:
    """The kinds of error a log shows: the message of each JSON line at error level or worse, and
    any plain line that starts with panic: or a Go fatal error."""
    kinds = set()
    for line in log.splitlines():
        line = line.strip()
        if line.startswith("{"):
            try:
                doc = json.loads(line)
            except ValueError:
                continue
            if str(doc.get("level", doc.get("severity", ""))).lower() in ERROR_LEVELS:
                kinds.add(str(doc.get("msg", doc.get("message", "error")))[:120])
        elif line.startswith(("panic:", "fatal error:")):
            kinds.add(line[:120])
    return kinds


METRIC_LINE_RE = re.compile(r"^(?P<name>[a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{(?P<labels>[^}]*)\})?\s+(?P<value>\S+)")


def read_series(texts: list[str]) -> dict[str, float]:
    """The figures the window reads, summed over every metrics listener (web and worker, 10#7):
    broadcasts published, signal publish failures and drops, HTTP answers in all and 5xx, and the
    lowest ergon_reverb_up (absent: 1)."""
    out = {"broadcasts": 0.0, "publish_failures": 0.0, "dropped": 0.0, "requests": 0.0, "5xx": 0.0, "reverb_up": 1.0}
    sums = {"ergon_broadcasts_published_total": "broadcasts", "ergon_signal_publish_failures_total": "publish_failures",
            "ergon_signals_dropped_total": "dropped", "ergon_http_requests_total": "requests"}
    for text in texts:
        for line in text.splitlines():
            m = METRIC_LINE_RE.match(line)
            if not m:
                continue
            name, labels, value = m.group("name"), m.group("labels") or "", float(m.group("value"))
            if name in sums:
                out[sums[name]] += value
            if name == "ergon_http_requests_total" and 'status_class="5xx"' in labels:
                out["5xx"] += value
            if name == "ergon_reverb_up":
                out["reverb_up"] = min(out["reverb_up"], value)
    return out


def metrics_texts(cluster: Cluster, get: Callable[..., Response] = http) -> list[str]:
    """/metrics of every container port named metrics on the app's pods, by pod IP (the poller runs
    in the app's namespace, which the network policy admits). DeployError when one cannot be read."""
    texts = []
    for p in live_pods(cluster.pods()):
        ip = p.get("status", {}).get("podIP")
        if not ip:
            continue
        for c in p.get("spec", {}).get("containers", []):
            for port in c.get("ports", []):
                if port.get("name") != "metrics":
                    continue
                r = get("GET", f"http://{ip}:{port['containerPort']}/metrics", timeout=5)
                if r.status != 200:
                    raise DeployError(f"metrics of {c.get('name')} at :{port['containerPort']}: HTTP {r.status}")
                texts.append(r.body.decode(errors="replace"))
    if not texts:
        raise DeployError("no metrics listener found on the app's pods")
    return texts


@dataclass
class Smoke:
    """The app as a client sees it, through its TLS proxy."""

    url: str
    token: str = ""
    get: Callable[..., Response] = field(default=http)
    agent_token: str = ""  # an agent credential with produce and consume (W4-16); empty = no task cycle
    lane: str = "smoke"
    clock: Callable[[], float] = field(default=time.time)
    # The metrics of every listener (web, worker); None: the live list check and the 5xx rate are
    # not checked (a run by hand outside the cluster).
    metrics: Callable[[], list[str]] | None = None
    sleep: Callable[[float], None] = field(default=time.sleep)
    live_seconds: float = 10.0

    def series(self) -> tuple[dict[str, float] | None, str]:
        """(figures, "") or (None, why) when there is no metrics source or one cannot be read."""
        if self.metrics is None:
            return None, "no metrics source"
        try:
            return read_series(self.metrics()), ""
        except DeployError as e:
            return None, str(e)

    def live(self, before: dict[str, float] | None, why: str) -> list[str]:
        """S-22 criterion 2, the Observer half: the smoke task's changes reach an open List live.
        Every List page listens on the instance channel, and every change publishes one signal to it,
        so the change reached each open List when a broadcast was published after it with the socket
        server up and no signal failed or was dropped (06#3). Read from the metrics, since the poller
        holds no web session (W5-12b)."""
        if before is None:
            return [f"live list check: metrics could not be read ({why})"]
        deadline = self.clock() + self.live_seconds
        while True:
            after, why = self.series()
            if after is None:
                return [f"live list check: metrics could not be read ({why})"]
            if after["broadcasts"] > before["broadcasts"] or self.clock() >= deadline:
                break
            self.sleep(1)
        problems = []
        if after["broadcasts"] <= before["broadcasts"]:
            problems.append(f"live list check: no broadcast published within {self.live_seconds:.0f} s of the smoke task")
        if after["reverb_up"] < 1:
            problems.append("live list check: the socket server is not reachable (ergon_reverb_up 0)")
        for k in ("publish_failures", "dropped"):
            if after[k] > before[k]:
                problems.append(f"live list check: {after[k] - before[k]:.0f} signal(s) {k.replace('_', ' ')} during the smoke")
        return problems

    def tool(self, name: str, args: dict, token: str) -> tuple[dict | None, str]:
        """One MCP tools/call (stateless: no handshake). (structuredContent, "") or (None, why)."""
        call = {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": name, "arguments": args}}
        r = self.get("POST", self.url + "/mcp", {
            "Authorization": f"Bearer {token}", "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream"}, json.dumps(call).encode())
        try:
            res = r.json().get("result") or {}
        except ValueError:
            return None, f"{name}: HTTP {r.status}"
        if r.status != 200 or res.get("isError") or not isinstance(res.get("structuredContent"), dict):
            return None, f"{name}: HTTP {r.status}" + (" (refused)" if res.get("isError") else "")
        return res["structuredContent"], ""

    def task_cycle(self) -> list[str]:
        """S-22 and E4.7: an agent token files a ready smoke task, claims it and completes it over
        MCP, so the window shows the whole Consumer path of the new image working. Stops at the
        first failing step and names it. The task stays as a done record (tag smoke)."""
        stamp = str(int(self.clock()))
        made, why = self.tool("task_create", {
            "title": f"deploy smoke {stamp}", "lane": self.lane, "tags": ["smoke"], "goal": "deploy smoke",
            "idempotency_key": f"smoke-create-{stamp}"}, self.agent_token)
        key = ((made or {}).get("task") or {}).get("key")
        if not key:
            return [f"smoke task: {why or 'task_create returned no task key'}"]
        ready, why = self.tool("task_ready", {"task": key, "idempotency_key": f"smoke-ready-{stamp}"}, self.agent_token)
        if not ready:
            return [f"smoke task {key}: {why}"]
        claim, why = self.tool("queue_claim", {
            "lane": self.lane, "task": key, "idempotency_key": f"smoke-claim-{stamp}"}, self.agent_token)
        attempt = ((claim or {}).get("attempt") or {}).get("id")
        if not (claim or {}).get("claimed") or not attempt:
            return [f"smoke task {key}: {why or 'queue_claim did not claim it'}"]
        done, why = self.tool("attempt_finish", {
            "attempt": attempt, "outcome": "done", "summary": "deploy smoke",
            "verified": "claimed and completed over MCP", "idempotency_key": f"smoke-finish-{stamp}"},
            self.agent_token)
        if not done:
            return [f"smoke task {key}: {why}"]
        status = ((done.get("task") or {}).get("status"))
        if status not in {"done", "in_review"}:
            return [f"smoke task {key}: ended {status or 'in no known'} status, not done"]
        return []

    def run(self) -> list[str]:
        """TS-15: health, the sign-in page, the Observer's List behind it (W5-12: a guest is sent
        from /tasks to /login, as the poller holds no web session), one MCP call, and with an agent
        credential the smoke task and the live list check."""
        problems = []
        for path in ("/up", "/"):
            r = self.get("GET", self.url + path)
            if r.status != 200:
                problems.append(f"GET {path}: HTTP {r.status}")
        r = self.get("GET", self.url + "/tasks", follow=False)
        if r.status not in {302, 303} or not r.headers.get("location", "").endswith("/login"):
            problems.append(f"GET /tasks (the List) as a guest: HTTP {r.status}, not sent to /login")
        if not self.token:
            problems.append("MCP: no smoke credential given")
            return problems
        call = {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
            "protocolVersion": "2025-11-25", "capabilities": {},
            "clientInfo": {"name": "ergon-smoke", "version": "1"}}}
        r = self.get("POST", self.url + "/mcp", {
            "Authorization": f"Bearer {self.token}", "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream"}, json.dumps(call).encode())
        try:
            ok = r.status == 200 and "protocolVersion" in r.json().get("result", {})
        except ValueError:
            ok = False
        if not ok:
            problems.append(f"MCP initialize: HTTP {r.status}")
        if ok and self.agent_token:
            before, why = self.series()
            cycle = self.task_cycle()
            problems += cycle
            if not cycle and self.metrics is not None:
                problems += self.live(before, why)
        return problems


def window(cluster: Cluster, smoke: Smoke, seconds: int, interval: int, known_kinds: set[str],
           sleep: Callable[[float], None] = time.sleep, clock: Callable[[], float] = time.monotonic) -> tuple[list[str], set[str]]:
    """The stability window (10#9). Returns (problems, error kinds seen). Checked: /up green and
    no pod restart or replacement for the whole window; no error kind outside known_kinds; the
    smoke once, with the live list check; the 5xx rate over the window under 2% (the Server Errors
    alert's threshold, 10#7) when the smoke has a metrics source."""
    start = clock()
    before = restarts(cluster.pods())
    first, why = smoke.series()
    problems = smoke.run()
    while not problems and clock() - start < seconds:
        sleep(interval)
        r = smoke.get("GET", smoke.url + "/up")
        if r.status != 200:
            problems.append(f"/up answered HTTP {r.status} during the window")
        now = restarts(cluster.pods())
        if now != before:
            problems.append(f"a pod restarted or was replaced during the window: {before} -> {now}")
    if smoke.metrics is not None and not problems:
        problems += error_rate(first, why, smoke.series())
    seen: set[str] = set()
    elapsed = int(clock() - start) + 5
    for p in cluster.pods():
        name = p.get("metadata", {}).get("name", "")
        for c in p.get("status", {}).get("containerStatuses", []):
            seen |= error_kinds(cluster.log(name, c.get("name", ""), elapsed))
    new = sorted(seen - known_kinds)
    if new:
        problems.append("new error kinds in the logs: " + "; ".join(new[:5]))
    return problems, seen


ERROR_RATE_LIMIT = 0.02  # the Server Errors alert's threshold (10#7)


def error_rate(first: dict[str, float] | None, why: str, last: tuple[dict[str, float] | None, str]) -> list[str]:
    """S-22 criterion 1: 5xx answers over the window stay under ERROR_RATE_LIMIT of all answers."""
    end, why_end = last
    if first is None or end is None:
        return [f"5xx rate: metrics could not be read ({why or why_end})"]
    total, errors = end["requests"] - first["requests"], end["5xx"] - first["5xx"]
    if total > 0 and errors / total > ERROR_RATE_LIMIT:
        return [f"5xx rate {errors / total:.1%} over the window ({errors:.0f} of {total:.0f}), above {ERROR_RATE_LIMIT:.0%}"]
    return []


# ---------------------------------------------------------------------------------------------
# The steps


@dataclass
class Config:
    repo: str
    image: str
    github_api: str = "https://api.github.com"
    work: Path = Path("/work")
    window_seconds: int = 900
    window_interval: int = 30
    rollout_seconds: int = 900
    digest_wait_seconds: int = 3600

    @classmethod
    def from_env(cls) -> Config:
        env = os.environ
        return cls(repo=env["ERGON_REPO"], image=env["ERGON_IMAGE"],
                   github_api=env.get("GITHUB_API", cls.github_api),
                   work=Path(env.get("WORK_DIR", "/work")),
                   window_seconds=int(env.get("WINDOW_SECONDS", "900")),
                   window_interval=int(env.get("WINDOW_INTERVAL", "30")),
                   rollout_seconds=int(env.get("ROLLOUT_SECONDS", "900")),
                   digest_wait_seconds=int(env.get("DIGEST_WAIT_SECONDS", "3600")))


def fetch_release(cfg: Config, state: dict) -> tuple[dict | None, str]:
    """The latest release, or None when GitHub says nothing changed since the ETag we hold. One
    conditional request; a 304 does not count against the rate limit."""
    override = os.environ.get("RELEASE_FILE")
    if override:
        return json.loads(Path(override).read_text()), ""
    headers = {"Accept": "application/vnd.github+json", "User-Agent": "ergon-pin-poller"}
    if state.get("etag"):
        headers["If-None-Match"] = state["etag"]
    r = http("GET", f"{cfg.github_api}/repos/{cfg.repo}/releases/latest", headers)
    if r.status == 304:
        return None, state["etag"]
    if r.status != 200:
        raise DeployError(f"asking GitHub for the latest release: HTTP {r.status}")
    return r.json(), r.headers.get("etag", "")


def step_check(cfg: Config, store: PinStore, state_store: State, report: Callable[[str], None],
               now: Callable[[], float] = time.time) -> int:
    for name in ("ref", "identity", "candidate.json", "verify.rc", "verify.log"):
        (cfg.work / name).unlink(missing_ok=True)
    state = state_store.load()
    text, _ = store.read()
    pinned = read_pin(text, cfg.image)
    release, etag = fetch_release(cfg, state)
    d = decide(release, cfg.image, pinned, state.get("refused", []), now(), cfg.digest_wait_seconds)
    print(f"check: {d.kind}: {d.reason}", flush=True)
    if d.kind == "wait":
        # Not ready is not an answer: keep the state as it is. Storing this ETag would turn the
        # next look into a 304 if the notes had not changed, and the release would never be read again.
        return 0
    if etag:
        state["etag"] = etag
    if d.kind == "refuse":
        report(f"ergon: NOT PINNED: {d.reason}")
        state.setdefault("refused", []).append(d.pin.version if d.pin else "")
        state.pop("etag", None)  # look again next time; skip comes from refused
    elif d.kind == "candidate" and d.pin:
        (cfg.work / "ref").write_text(f"{cfg.image}@{d.pin.digest}\n")
        (cfg.work / "identity").write_text(signer_identity(cfg.repo, d.pin.version) + "\n")
        (cfg.work / "candidate.json").write_text(json.dumps({"version": d.pin.version, "digest": d.pin.digest}))
    state_store.save(state)
    return 0


@dataclass
class Deployer:
    cfg: Config
    store: PinStore
    cluster: Cluster
    smoke: Smoke
    state_store: State
    report: Callable[[str], None]
    sleep: Callable[[float], None] = time.sleep
    clock: Callable[[], float] = time.monotonic

    def wait_for(self, digest: str) -> list[str]:
        deadline = self.clock() + self.cfg.rollout_seconds
        problems = running_image_problems(self.cluster.pods(), self.cfg.image, digest)
        while problems and self.clock() < deadline:
            self.sleep(10)
            problems = running_image_problems(self.cluster.pods(), self.cfg.image, digest)
        return problems

    def finished_since(self, left: dict[str, str]) -> list[str]:
        """Pods that finished after the pin (evicted, or their node went down), a healthy replacement
        or not: only those already finished before it (left) say nothing about the new release."""
        now = finished_pods(self.cluster.pods())
        return [f"{name}: finished during the deploy" for uid, name in sorted(now.items()) if uid not in left]

    def pin(self, new: Pin, message: str) -> Pin:
        text, rev = self.store.read()
        old = read_pin(text, self.cfg.image)
        self.store.write(write_pin(text, self.cfg.image, new), rev, message)
        return old

    def apply(self) -> int:
        cand = self.cfg.work / "candidate.json"
        if not cand.exists():
            print("apply: nothing to pin", flush=True)
            return 0
        c = json.loads(cand.read_text())
        new = Pin(c["version"], c["digest"])
        rc_file = self.cfg.work / "verify.rc"
        rc = rc_file.read_text().strip() if rc_file.exists() else "missing"
        state = self.state_store.load()
        if rc != "0":
            log = (self.cfg.work / "verify.log")
            tail = log.read_text()[-600:] if log.exists() else "(no verification log)"
            self.report(f"ergon: NOT PINNED: v{new.version} {self.cfg.image}@{new.digest} did not verify "
                        f"(signature or build provenance, exit {rc}):\n{tail}")
            state.setdefault("refused", []).append(new.version)
            self.state_store.save(state)
            return 1
        left = finished_pods(self.cluster.pods())
        old = self.pin(new, f"deploy: pin ergon {new.version}\n\n{self.cfg.image}@{new.digest}\n"
                            "Signature and build provenance verified (signer: the release workflow at "
                            f"v{new.version}).")
        self.report(f"ergon: pinned v{new.version} ({new.digest[:19]}…), was v{old.version}; waiting for the rollout")
        problems = self.wait_for(new.digest) or self.finished_since(left)
        seen: set[str] = set()
        if not problems:
            problems, seen = window(self.cluster, self.smoke, self.cfg.window_seconds, self.cfg.window_interval,
                                    set(state.get("known_error_kinds", [])), self.sleep, self.clock)
            problems = problems or self.finished_since(left)
        if not problems:
            state["known_error_kinds"] = sorted(set(state.get("known_error_kinds", [])) | seen)
            self.state_store.save(state)
            unchecked = "" if self.smoke.metrics is not None and self.smoke.agent_token else \
                " (not checked: the live list update and the 5xx rate need the smoke agent credential and the metrics)"
            self.report(f"ergon: v{new.version} is running and passed the {self.cfg.window_seconds // 60} min window{unchecked}")
            return 0
        return self.roll_back(new, old, problems, state)

    def roll_back(self, new: Pin, old: Pin, problems: list[str], state: dict) -> int:
        reason = "; ".join(problems[:5])
        self.pin(old, f"deploy: roll back ergon to {old.version}\n\nv{new.version} failed after deploy: {reason}")
        state.setdefault("refused", []).append(new.version)
        self.state_store.save(state)
        back = self.wait_for(old.digest)
        result = "the previous image runs again" if not back else "the previous image is NOT running: " + "; ".join(back[:3])
        self.report(f"ergon: ROLLED BACK v{new.version} -> v{old.version}: {reason}. {result}")
        return 1


# ---------------------------------------------------------------------------------------------
# Wiring


def _store() -> PinStore:
    env = os.environ
    if env.get("PIN_FILE_LOCAL"):
        return FilePinStore(env["PIN_FILE_LOCAL"])
    token = Path(env["PIN_TOKEN_FILE"]).read_text().strip() if env.get("PIN_TOKEN_FILE") else env.get("PIN_TOKEN", "")
    return ForgejoPinStore(env["PIN_REPO_API"], env["PIN_FILE"], env.get("PIN_BRANCH", "main"), token)


def _state() -> State:
    env = os.environ
    if env.get("STATE_FILE"):
        return FileState(env["STATE_FILE"])
    return ConfigMapState(env["NAMESPACE"], env.get("STATE_CONFIGMAP", "ergon-pin-poller-state"))


def _cluster() -> Cluster:
    env = os.environ
    if env.get("PODS_FILE"):
        return FileCluster(env["PODS_FILE"])
    return KubeCluster(env["NAMESPACE"], env.get("SELECTOR", "app=ergon"))


def _smoke() -> Smoke:
    env = os.environ
    token = Path(env["SMOKE_TOKEN_FILE"]).read_text().strip() if env.get("SMOKE_TOKEN_FILE") else ""
    agent = Path(env["SMOKE_AGENT_TOKEN_FILE"]).read_text().strip() if env.get("SMOKE_AGENT_TOKEN_FILE") else ""
    cluster = _cluster() if env.get("NAMESPACE") or env.get("PODS_FILE") else None
    return Smoke(env["APP_URL"].rstrip("/"), token, agent_token=agent, lane=env.get("SMOKE_LANE", "smoke"),
                 metrics=(lambda: metrics_texts(cluster)) if cluster else None)


def main(argv: list[str]) -> int:
    if len(argv) < 2 or argv[1] not in {"check", "apply", "running-image", "smoke", "window"}:
        print(__doc__)
        return 2
    report = make_reporter(os.environ.get("NOTIFY_WEBHOOK", ""))
    try:
        cmd = argv[1]
        if cmd == "running-image":
            digest = argv[2] if len(argv) > 2 else read_pin(_store().read()[0], os.environ["ERGON_IMAGE"]).digest
            problems = running_image_problems(_cluster().pods(), os.environ["ERGON_IMAGE"], digest)
            print("running-image: " + ("ok, every container of the image runs " + digest if not problems else "; ".join(problems)))
            return 1 if problems else 0
        if cmd == "smoke":
            problems = _smoke().run()
            print("smoke: " + ("ok" if not problems else "; ".join(problems)))
            return 1 if problems else 0
        cfg = Config.from_env()
        if cmd == "check":
            return step_check(cfg, _store(), _state(), report)
        deployer = Deployer(cfg, _store(), _cluster(), _smoke(), _state(), report)
        if cmd == "window":
            problems, _ = window(deployer.cluster, deployer.smoke, cfg.window_seconds, cfg.window_interval, set())
            print("window: " + ("passed" if not problems else "; ".join(problems)))
            return 1 if problems else 0
        return deployer.apply()
    except (DeployError, KeyError, OSError, ValueError) as e:
        report(f"ergon deploy {argv[1]}: FAILED: {e}")
        return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv))
