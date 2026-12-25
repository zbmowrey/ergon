"""Tests of deploy/ergon_deploy.py and deploy/verify.sh (docs/10-hosting-and-deploy.md 6 and 9).

Run: python3 -m unittest discover -s deploy -p 'test_*.py' (just deploy-test).
"""

from __future__ import annotations

import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

import ergon_deploy as d

IMAGE = "ghcr.io/example/ergon"
OLD = d.Pin("0.1.0", "sha256:" + "a" * 64)
NEW = d.Pin("0.2.0", "sha256:" + "b" * 64)
HERE = Path(__file__).resolve().parent

PIN_FILE = f"""spec:
  template:
    spec:
      initContainers:
        - name: migrate
          image: {IMAGE}:0.1.0@{OLD.digest}
      containers:
        - name: web
          image: {IMAGE}:0.1.0@{OLD.digest}
        - name: tls
          image: caddy:2@sha256:{"c" * 64}
        - name: worker
          image: {IMAGE}:0.1.0@{OLD.digest}
"""


PUBLISHED = "2026-12-12T14:51:36Z"
PUBLISHED_AT = 1797087096.0  # the same instant in epoch seconds


def release(tag: str = "v0.2.0", digest: str = NEW.digest, **kw: object) -> dict:
    body = f"## {tag}\n\n### Container image\n\n`{IMAGE}@{digest}` (linux/amd64, linux/arm64)\n"
    return {"tag_name": tag, "draft": False, "prerelease": False, "body": body, **kw}


def pod(digest: str, uid: str = "u1", restarts: int = 0, ready: bool = True) -> dict:
    def c(n: str, image: str = IMAGE, d_: str = digest) -> dict:
        return {"name": n, "image": f"{image}:0.0.0@{d_}", "imageID": f"{image}@{d_}", "ready": ready, "restartCount": restarts}

    return {"metadata": {"name": "ergon-1", "uid": uid},
            "status": {"initContainerStatuses": [c("migrate")],
                       "containerStatuses": [c("web"), c("tls", "docker.io/library/caddy", "sha256:" + "c" * 64), c("worker")]}}


def finished(digest: str, phase: str = "Succeeded", uid: str = "left") -> dict:
    """A pod its node shut down or evicted: still listed, not being deleted, no container running."""
    p = pod(digest, uid=uid, ready=False)
    p["metadata"]["name"] = f"ergon-{uid}"
    p["status"]["phase"] = phase
    return p


class FakeCluster:
    """Pods that move to the newest pinned digest after one look, as a rollout would."""

    def __init__(self, store: d.FilePinStore, logs: str = ""):
        self.store, self.logs, self.looks = store, logs, 0

    def pods(self) -> list[dict]:
        self.looks += 1
        return [pod(d.read_pin(self.store.path.read_text(), IMAGE).digest)]

    def log(self, pod_name: str, container: str, since_seconds: int) -> str:
        return self.logs


def answers(codes: dict[str, int]):
    """An http stand-in: status by path; MCP initialize answers with a protocolVersion."""

    def get(method: str, url: str, headers=None, body=None, **kw) -> d.Response:
        path = "/" + url.split("/", 3)[3] if url.count("/") >= 3 else "/"
        if path == "/tasks" and path not in codes:
            return d.Response(302, {"location": "https://app/login"}, b"")
        status = codes.get(path, 200)
        doc = {"result": {"protocolVersion": "2025-11-25"}} if path == "/mcp" else {}
        return d.Response(status, {}, json.dumps(doc).encode())

    return get


def mcp_agent(fail: str = "", status: str = "done"):
    """An http stand-in for the smoke task cycle: tools/call answers; `fail` names a tool to refuse."""
    calls: list[str] = []

    def get(method: str, url: str, headers=None, body=None, **kw) -> d.Response:
        if url.endswith("/tasks"):
            return d.Response(302, {"location": "https://app/login"}, b"")
        if not url.endswith("/mcp"):
            return d.Response(200, {}, b"{}")
        req = json.loads(body)
        if req["method"] == "initialize":
            return d.Response(200, {}, json.dumps({"result": {"protocolVersion": "2025-11-25"}}).encode())
        name = req["params"]["name"]
        calls.append(name)
        if name == fail:
            return d.Response(200, {}, json.dumps({"result": {"isError": True, "content": []}}).encode())
        sc = {"task_create": {"task": {"key": "ERG-1"}}, "task_ready": {"task": {"status": "ready"}}, "queue_claim": {"claimed": True, "attempt": {"id": "a-1"}},
              "attempt_finish": {"task": {"status": status}}}[name]
        return d.Response(200, {}, json.dumps({"result": {"structuredContent": sc}}).encode())

    get.calls = calls  # type: ignore[attr-defined]
    return get


class SmokeTaskTest(unittest.TestCase):
    def smoke(self, get) -> d.Smoke:
        return d.Smoke("https://app", "t", get, agent_token="agent", clock=lambda: 1.0)

    def test_the_cycle_creates_claims_and_finishes_in_order(self) -> None:
        get = mcp_agent()
        self.assertEqual(self.smoke(get).run(), [])
        self.assertEqual(get.calls, ["task_create", "task_ready", "queue_claim", "attempt_finish"])

    def test_each_failing_step_is_named_and_stops_the_cycle(self) -> None:
        for step, later in (("task_create", []), ("task_ready", ["task_create"]), ("queue_claim", ["task_create", "task_ready"]), ("attempt_finish", ["task_create", "task_ready", "queue_claim"])):
            get = mcp_agent(fail=step)
            problems = self.smoke(get).run()
            self.assertEqual(len(problems), 1, step)
            self.assertIn(step if step == "task_create" else "ERG-1", problems[0])
            self.assertEqual(get.calls, [*later, step])

    def test_a_task_that_does_not_end_done_fails(self) -> None:
        self.assertIn("not done", self.smoke(mcp_agent(status="ready")).run()[0])

    def test_without_an_agent_token_the_cycle_is_skipped(self) -> None:
        get = mcp_agent()
        self.assertEqual(d.Smoke("https://app", "t", get).run(), [])
        self.assertEqual(get.calls, [])

def metrics_text(broadcasts: float = 0, failures: float = 0, ok: float = 100, errors: float = 0, reverb: float = 1) -> str:
    return (f"ergon_broadcasts_published_total {broadcasts}\nergon_signal_publish_failures_total {failures}\n"
            f"ergon_signals_dropped_total 0\nergon_reverb_up {reverb}\n"
            f'ergon_http_requests_total{{surface="page",route="/tasks",status_class="2xx"}} {ok}\n'
            f'ergon_http_requests_total{{surface="api",route="/x",status_class="5xx"}} {errors}\n')


class ListAndLiveTest(unittest.TestCase):
    """W5-12: the smoke reads the List (a guest is sent to /login) and checks the live path."""

    def smoke(self, readings: list[str], get=None) -> d.Smoke:
        seq = iter(readings)
        last = [readings[-1]]

        def metrics() -> list[str]:
            last[0] = next(seq, last[0])
            return [last[0]]

        clock = Clock()
        return d.Smoke("https://app", "t", get or mcp_agent(), agent_token="agent", clock=clock,
                       metrics=metrics, sleep=clock.sleep)

    def test_a_list_that_is_not_behind_sign_in_fails(self) -> None:
        self.assertIn("GET /tasks (the List) as a guest: HTTP 200, not sent to /login",
                      d.Smoke("https://app", "t", answers({"/tasks": 200})).run())
        self.assertIn("GET /tasks (the List) as a guest: HTTP 404, not sent to /login",
                      d.Smoke("https://app", "t", answers({"/tasks": 404})).run())

    def test_S22_AC2_a_broadcast_after_the_smoke_task_passes(self) -> None:
        self.assertEqual(self.smoke([metrics_text(5), metrics_text(5), metrics_text(6)]).run(), [])

    def test_no_broadcast_within_the_limit_fails(self) -> None:
        problems = self.smoke([metrics_text(5)]).run()
        self.assertEqual(problems, ["live list check: no broadcast published within 10 s of the smoke task"])

    def test_socket_down_or_failed_publishes_fail(self) -> None:
        problems = self.smoke([metrics_text(5), metrics_text(6, failures=1, reverb=0)]).run()
        self.assertIn("live list check: the socket server is not reachable (ergon_reverb_up 0)", problems)
        self.assertIn("live list check: 1 signal(s) publish failures during the smoke", problems)

    def test_unreadable_metrics_fail(self) -> None:
        def broken() -> list[str]:
            raise d.DeployError("metrics of worker at :9091: HTTP 0")

        s = d.Smoke("https://app", "t", mcp_agent(), agent_token="agent", metrics=broken)
        self.assertEqual(s.run(), ["live list check: metrics could not be read (metrics of worker at :9091: HTTP 0)"])

    def test_S22_AC1_the_5xx_rate_over_the_window(self) -> None:
        first = d.read_series([metrics_text(ok=100, errors=0)])
        self.assertEqual(d.error_rate(first, "", (d.read_series([metrics_text(ok=199, errors=1)]), "")), [])
        self.assertEqual(d.error_rate(first, "", (d.read_series([metrics_text(ok=190, errors=10)]), "")),
                         ["5xx rate 10.0% over the window (10 of 100), above 2%"])
        self.assertEqual(d.error_rate(None, "down", (None, "")), ["5xx rate: metrics could not be read (down)"])

    def test_metrics_are_read_from_every_listener_by_pod_ip(self) -> None:
        pods = [{"metadata": {"name": "ergon-1"}, "status": {"podIP": "192.0.2.9"},
                 "spec": {"containers": [{"name": "web", "ports": [{"name": "http", "containerPort": 8000}, {"name": "metrics", "containerPort": 9090}]},
                                         {"name": "worker", "ports": [{"name": "metrics", "containerPort": 9091}]}]}}]

        class C:
            def pods(self) -> list[dict]:
                return pods

        asked: list[str] = []

        def get(method: str, url: str, *a: object, **kw: object) -> d.Response:
            asked.append(url)
            return d.Response(200, {}, metrics_text(2).encode())

        self.assertEqual(d.read_series(d.metrics_texts(C(), get))["broadcasts"], 4.0)
        self.assertEqual(asked, ["http://192.0.2.9:9090/metrics", "http://192.0.2.9:9091/metrics"])
        # A finished pod may keep its address (ERG-2579); nothing listens there.
        pods.append({**pods[0], "status": {"podIP": "192.0.2.8", "phase": "Succeeded"}})
        d.metrics_texts(C(), get)
        self.assertEqual(asked[2:], asked[:2])


class Clock:
    def __init__(self) -> None:
        self.now = 0.0

    def __call__(self) -> float:
        return self.now

    def sleep(self, s: float) -> None:
        self.now += s


class Base(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp())
        (self.tmp / "work").mkdir()
        (self.tmp / "pin.yaml").write_text(PIN_FILE)
        self.store = d.FilePinStore(str(self.tmp / "pin.yaml"))
        self.state = d.FileState(str(self.tmp / "state.json"))
        self.reports: list[str] = []
        self.cfg = d.Config(repo="example/ergon", image=IMAGE, work=self.tmp / "work",
                            window_seconds=120, window_interval=30, rollout_seconds=60)

    def check(self, rel: dict) -> int:
        (self.tmp / "release.json").write_text(json.dumps(rel))
        os.environ["RELEASE_FILE"] = str(self.tmp / "release.json")
        try:
            return d.step_check(self.cfg, self.store, self.state, self.reports.append)
        finally:
            del os.environ["RELEASE_FILE"]

    def poll(self, rel: dict, etag: str, age: float) -> int:
        """check against a stand-in for GitHub that answers 200 with rel and etag, age seconds
        after the release was published; the request's headers are kept in self.asked."""
        self.asked: dict[str, str] = {}

        def github(method: str, url: str, headers: dict[str, str] | None = None, *a: object, **kw: object) -> d.Response:
            self.asked = dict(headers or {})
            return d.Response(200, {"etag": etag}, json.dumps(rel).encode())

        real, d.http = d.http, github
        try:
            return d.step_check(self.cfg, self.store, self.state, self.reports.append, lambda: PUBLISHED_AT + age)
        finally:
            d.http = real

    def deployer(self, codes: dict[str, int] | None = None, logs: str = "") -> d.Deployer:
        clock = Clock()
        return d.Deployer(self.cfg, self.store, FakeCluster(self.store, logs), d.Smoke("https://app", "t", answers(codes or {})),
                          self.state, self.reports.append, clock.sleep, clock)

    def verified(self, rc: int) -> None:
        (self.cfg.work / "verify.rc").write_text(f"{rc}\n")
        (self.cfg.work / "verify.log").write_text("Error: no matching signatures\n" if rc else "ok\n")


class PinFileTest(unittest.TestCase):
    def test_reads_the_one_pin_and_rewrites_every_line_of_the_image(self) -> None:
        self.assertEqual(d.read_pin(PIN_FILE, IMAGE), OLD)
        out = d.write_pin(PIN_FILE, IMAGE, NEW)
        self.assertEqual(out.count(f"{IMAGE}:0.2.0@{NEW.digest}"), 3)
        self.assertIn("caddy:2@sha256:" + "c" * 64, out)
        self.assertEqual(d.read_pin(out, IMAGE), NEW)

    def test_refuses_a_pin_file_whose_lines_disagree(self) -> None:
        mixed = PIN_FILE.replace(f"0.1.0@{OLD.digest}", f"0.2.0@{NEW.digest}", 1)
        with self.assertRaisesRegex(d.DeployError, "different pins"):
            d.read_pin(mixed, IMAGE)
        with self.assertRaisesRegex(d.DeployError, "names no"):
            d.read_pin("image: other@sha256:" + "a" * 64, IMAGE)


class DecideTest(unittest.TestCase):
    def test_nothing_new(self) -> None:
        self.assertEqual(d.decide(None, IMAGE, OLD, []).kind, "none")
        self.assertEqual(d.decide(release("v0.1.0", OLD.digest), IMAGE, OLD, []).kind, "none")
        self.assertEqual(d.decide(release("v0.0.9"), IMAGE, OLD, []).kind, "none")

    def test_a_refused_version_is_not_reported_again(self) -> None:
        self.assertEqual(d.decide(release(), IMAGE, OLD, ["0.2.0"]).kind, "skip")

    def test_notes_without_exactly_one_digest_are_refused(self) -> None:
        r = release()
        r["body"] += f"\n`{IMAGE}@sha256:{'d' * 64}`"
        self.assertEqual(d.decide(r, IMAGE, OLD, []).kind, "refuse")
        r["body"] = "no image"
        self.assertEqual(d.decide(r, IMAGE, OLD, []).kind, "refuse")

    def test_notes_without_a_digest_wait_only_while_the_release_is_fresh(self) -> None:
        r = release(published_at=PUBLISHED)
        r["body"] = "no image yet"

        def kind(age: float, rel: dict = r) -> str:
            return d.decide(rel, IMAGE, OLD, [], PUBLISHED_AT + age, 3600).kind

        self.assertEqual(kind(24), "wait")
        self.assertEqual(kind(-30), "wait")  # the poller's clock is behind GitHub's
        self.assertEqual(kind(3599), "wait")
        self.assertEqual(kind(3600), "refuse")
        self.assertEqual(kind(24, {**r, "published_at": None}), "refuse")  # no date, no wait
        self.assertEqual(kind(24, {**r, "published_at": "soon"}), "refuse")
        two = release(published_at=PUBLISHED)
        two["body"] += f"\n`{IMAGE}@sha256:{'d' * 64}`"
        self.assertEqual(kind(24, two), "refuse")  # two digests are wrong at any age
        self.assertEqual(kind(24, {**r, "prerelease": True}), "refuse")
        self.assertEqual(d.decide(r, IMAGE, OLD, ["0.2.0"], PUBLISHED_AT + 24, 3600).kind, "skip")
        self.assertEqual(d.release_age({"published_at": PUBLISHED}, PUBLISHED_AT + 24), 24)

    def test_the_signer_is_the_release_workflow_at_the_tag(self) -> None:
        self.assertEqual(d.signer_identity("example/ergon", "0.2.0"),
                         "https://github.com/example/ergon/.github/workflows/release.yml@refs/tags/v0.2.0")


class S23Test(Base):
    def test_S23_AC1_a_new_stable_release_is_verified_then_pinned_by_digest(self) -> None:
        self.assertEqual(self.check(release()), 0)
        self.assertEqual((self.cfg.work / "ref").read_text().strip(), f"{IMAGE}@{NEW.digest}")
        self.assertIn("@refs/tags/v0.2.0", (self.cfg.work / "identity").read_text())
        self.verified(0)
        self.assertEqual(self.deployer().apply(), 0)
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), NEW)
        self.assertEqual(len(self.store.commits), 1)
        self.assertIn("passed the 2 min window", self.reports[-1])

    def fresh(self) -> dict:
        """A release as GitHub shows it before the release workflow has added the image to the notes."""
        return {**release(published_at=PUBLISHED), "body": "## v0.2.0\n\n### Bug Fixes\n\n* something\n"}

    def test_S23_AC1_a_fresh_release_whose_notes_lack_the_digest_is_not_ready(self) -> None:
        before = {"etag": 'W/"old"', "refused": ["0.1.5"]}
        self.state.save(dict(before))
        self.assertEqual(self.poll(self.fresh(), 'W/"fresh"', age=24), 0)
        self.assertEqual(self.asked.get("If-None-Match"), 'W/"old"')
        self.assertEqual(self.state.load(), before)  # refused and the ETag unchanged
        self.assertEqual(self.reports, [])
        self.assertFalse((self.cfg.work / "ref").exists())
        self.assertEqual(self.deployer().apply(), 0)  # nothing to pin
        self.assertEqual(self.store.path.read_text(), PIN_FILE)
        self.assertEqual(self.poll(self.fresh(), 'W/"fresh"', age=924), 0)  # the next run asks as before
        self.assertEqual(self.asked.get("If-None-Match"), 'W/"old"')
        self.assertEqual(self.state.load(), before)

    def test_S23_AC1_a_later_poll_that_finds_the_digest_pins_the_release(self) -> None:
        self.assertEqual(self.poll(self.fresh(), 'W/"fresh"', age=24), 0)
        self.assertEqual(self.poll(release(published_at=PUBLISHED), 'W/"ready"', age=924), 0)
        self.assertEqual((self.cfg.work / "ref").read_text().strip(), f"{IMAGE}@{NEW.digest}")
        self.assertEqual(self.state.load(), {"etag": 'W/"ready"'})
        self.verified(0)
        self.assertEqual(self.deployer().apply(), 0)
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), NEW)
        self.assertEqual(len(self.reports), 2)  # pinned, passed the window; no report while it waited

    def test_S23_AC2_a_release_still_without_its_digest_past_the_wait_is_refused(self) -> None:
        self.assertEqual(self.poll(self.fresh(), 'W/"fresh"', age=self.cfg.digest_wait_seconds - 1), 0)
        self.assertEqual(self.reports, [])
        self.assertEqual(self.poll(self.fresh(), 'W/"fresh"', age=self.cfg.digest_wait_seconds), 0)
        self.assertIn("NOT PINNED: v0.2.0: the release notes name 0 image digests", self.reports[-1])
        self.assertEqual(self.state.load(), {"refused": ["0.2.0"]})
        self.assertFalse((self.cfg.work / "ref").exists())
        self.assertEqual(self.poll(release(published_at=PUBLISHED), 'W/"late"', age=7200), 0)  # refused stays refused
        self.assertFalse((self.cfg.work / "ref").exists())
        self.assertEqual(len(self.reports), 1)

    def test_S23_AC2_a_release_that_does_not_verify_pins_nothing_and_is_reported(self) -> None:
        self.check(release())
        self.verified(1)
        self.assertEqual(self.deployer().apply(), 1)
        self.assertEqual(self.store.path.read_text(), PIN_FILE)
        self.assertIn("NOT PINNED: v0.2.0", self.reports[-1])
        self.assertIn("no matching signatures", self.reports[-1])
        self.assertEqual(self.check(release()), 0)  # the next look does not report it again
        self.assertFalse((self.cfg.work / "ref").exists())
        self.assertEqual(len(self.reports), 1)

    def test_S23_AC2_verify_sh_records_a_failed_check(self) -> None:
        (self.cfg.work / "ref").write_text(f"{IMAGE}@{NEW.digest}\n")
        (self.cfg.work / "identity").write_text("x\n")
        fake = self.tmp / "cosign"
        fake.write_text("#!/bin/sh\necho \"Error: no signatures found for $2\" >&2\nexit 10\n")
        fake.chmod(0o755)
        env = {**os.environ, "WORK_DIR": str(self.cfg.work), "COSIGN": str(fake)}
        out = subprocess.run(["sh", str(HERE / "verify.sh")], env=env, capture_output=True, text=True, check=False)
        self.assertEqual(out.returncode, 0)
        self.assertEqual((self.cfg.work / "verify.rc").read_text().strip(), "10")
        self.assertIn("no signatures found", (self.cfg.work / "verify.log").read_text())

    def test_S23_AC3_a_pre_release_is_not_pinned(self) -> None:
        self.assertEqual(self.check(release("v0.2.0-rc.1", prerelease=True)), 0)
        self.assertFalse((self.cfg.work / "ref").exists())
        self.assertIn("NOT PINNED", self.reports[-1])
        self.assertIn("pre-release", self.reports[-1])
        self.assertEqual(self.deployer().apply(), 0)  # nothing to pin
        self.assertEqual(self.store.path.read_text(), PIN_FILE)


class RollBackTest(Base):
    def setUp(self) -> None:
        super().setUp()
        self.check(release())
        self.verified(0)

    def test_a_finished_pod_of_the_old_release_does_not_roll_back(self) -> None:
        """ERG-2579: 1.0.0 was rolled back for a 0.37.0 pod that a node shutdown had finished."""
        dep = self.deployer()
        look = dep.cluster.pods
        dep.cluster.pods = lambda: [finished(OLD.digest), *look()]
        self.assertEqual(dep.apply(), 0)
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), NEW)
        self.assertEqual(self.state.load().get("refused", []), [])

    def test_a_pod_that_finishes_after_the_pin_rolls_back(self) -> None:
        """An evicted pod of the new release fails it, though its replacement is healthy: seen after
        the rollout (look 3) or only after the window (look 9; it began and ended between looks)."""
        for since in (3, 9):
            with self.subTest(since=since):
                self.setUp()
                dep = self.deployer()
                look = dep.cluster.pods
                dep.cluster.pods = lambda look=look, dep=dep, since=since: [
                    *look(), *([finished(NEW.digest, "Failed")] if dep.cluster.looks >= since else [])]
                self.assertEqual(dep.apply(), 1)
                self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), OLD)
                self.assertIn("ergon-left: finished during the deploy", self.reports[-1])

    def test_a_failed_smoke_puts_the_previous_pin_back(self) -> None:
        self.assertEqual(self.deployer({"/mcp": 401}).apply(), 1)
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), OLD)
        self.assertEqual(len(self.store.commits), 2)
        self.assertIn("roll back ergon to 0.1.0", self.store.commits[1])
        self.assertIn("ROLLED BACK v0.2.0 -> v0.1.0", self.reports[-1])
        self.assertIn("the previous image runs again", self.reports[-1])

    def test_S22_AC3_a_failed_smoke_task_puts_the_previous_pin_back(self) -> None:
        clock = Clock()
        smoke = d.Smoke("https://app", "t", mcp_agent(fail="queue_claim"), agent_token="agent")
        dep = d.Deployer(self.cfg, self.store, FakeCluster(self.store, ""), smoke, self.state, self.reports.append, clock.sleep, clock)
        self.assertEqual(dep.apply(), 1)
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), OLD)
        self.assertIn("ROLLED BACK", self.reports[-1])
        self.assertIn("ERG-1", self.reports[-1])

    def test_a_passing_smoke_task_keeps_the_new_pin(self) -> None:
        clock = Clock()
        smoke = d.Smoke("https://app", "t", mcp_agent(), agent_token="agent")
        dep = d.Deployer(self.cfg, self.store, FakeCluster(self.store, ""), smoke, self.state, self.reports.append, clock.sleep, clock)
        self.assertEqual(dep.apply(), 0)
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), NEW)

    def test_a_new_error_kind_in_the_window_rolls_back(self) -> None:
        logs = '{"level":"ERROR","msg":"store: connection refused"}\n{"level":"info","msg":"ok"}\n'
        self.assertEqual(self.deployer(logs=logs).apply(), 1)
        self.assertIn("store: connection refused", self.reports[-1])
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), OLD)


def RI(pods: list[dict], digest: str) -> list[str]:
    return d.running_image_problems(pods, IMAGE, digest)


class ChecksTest(unittest.TestCase):
    def test_running_image_reads_every_container_including_init(self) -> None:
        self.assertEqual(RI([pod(NEW.digest)], NEW.digest), [])
        p = pod(NEW.digest)
        p["status"]["initContainerStatuses"][0]["imageID"] = f"{IMAGE}@{OLD.digest}"
        self.assertEqual(len(RI([p], NEW.digest)), 1)
        self.assertIn("not ready", RI([pod(NEW.digest, ready=False)], NEW.digest)[0])
        self.assertEqual(RI([], NEW.digest), ["no pod is running"])
        other = pod(NEW.digest)
        for s in other["status"]["initContainerStatuses"] + other["status"]["containerStatuses"]:
            s["image"] = "sha256:" + "e" * 64
            s["imageID"] = "docker.io/library/caddy@sha256:" + "c" * 64
        self.assertIn("no container runs", RI([other], NEW.digest)[0])
        self.assertEqual(d._repository("reg:5000/o/ergon:1.0"), "reg:5000/o/ergon")
        self.assertEqual(d._repository("reg:5000/o/ergon"), "reg:5000/o/ergon")
        gone = pod(OLD.digest)
        gone["metadata"]["deletionTimestamp"] = "now"
        self.assertEqual(RI([gone, pod(NEW.digest)], NEW.digest), [])

    def test_a_finished_pod_is_no_running_pod(self) -> None:
        """ERG-2579: a node shutdown leaves its pods behind as Succeeded, for days."""
        for phase in ("Succeeded", "Failed"):
            left = finished(OLD.digest, phase)
            self.assertEqual(RI([left, pod(NEW.digest)], NEW.digest), [])
            self.assertEqual(RI([left], NEW.digest), ["no pod is running"])
            self.assertEqual(d.restarts([left, pod(NEW.digest)]), {"u1": 0})
        # A pod that still runs the old digest, or is not ready, holds the rollout as before.
        self.assertIn("web: runs", "; ".join(RI([pod(OLD.digest, uid="u2"), pod(NEW.digest)], NEW.digest)))
        self.assertIn("not ready", "; ".join(RI([pod(NEW.digest, uid="u2", ready=False), pod(NEW.digest)], NEW.digest)))

    def test_the_new_pod_finishing_in_the_window_fails_it(self) -> None:
        clock = Clock()
        seq = iter([[pod(NEW.digest)]] + [[finished(NEW.digest, "Failed", uid="u1"), pod(NEW.digest, uid="u2")]] * 9)

        class C:
            def pods(self) -> list[dict]:
                return next(seq)

            def log(self, *a: object) -> str:
                return ""

        problems, _ = d.window(C(), d.Smoke("https://app", "t", answers({})), 60, 30, set(), clock.sleep, clock)
        self.assertIn("replaced", problems[0])

    def test_error_kinds(self) -> None:
        log = '{"level":"error","msg":"a"}\n{"severity":"FATAL","message":"b"}\nplain\npanic: c\n{bad\n'
        self.assertEqual(d.error_kinds(log), {"a", "b", "panic: c"})

    def test_a_restart_in_the_window_fails_it(self) -> None:
        clock = Clock()
        seq = iter([[pod(NEW.digest)], [pod(NEW.digest, restarts=1)]] + [[pod(NEW.digest, restarts=1)]] * 9)

        class C:
            def pods(self) -> list[dict]:
                return next(seq)

            def log(self, *a: object) -> str:
                return ""

        problems, _ = d.window(C(), d.Smoke("https://app", "t", answers({})), 60, 30, set(), clock.sleep, clock)
        self.assertIn("restarted", problems[0])

    def test_smoke_needs_a_token_for_mcp(self) -> None:
        self.assertEqual(d.Smoke("https://app", "", answers({})).run(), ["MCP: no smoke credential given"])
        self.assertEqual(d.Smoke("https://app", "t", answers({"/up": 503})).run(), ["GET /up: HTTP 503"])


if __name__ == "__main__":
    unittest.main()
