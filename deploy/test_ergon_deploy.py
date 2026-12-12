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


def release(tag: str = "v0.2.0", digest: str = NEW.digest, **kw: object) -> dict:
    body = f"## {tag}\n\n### Container image\n\n`{IMAGE}@{digest}` (linux/amd64, linux/arm64)\n"
    return {"tag_name": tag, "draft": False, "prerelease": False, "body": body, **kw}


def pod(digest: str, uid: str = "u1", restarts: int = 0, ready: bool = True) -> dict:
    def c(n: str, image: str = IMAGE, d_: str = digest) -> dict:
        return {"name": n, "image": f"{image}:0.0.0@{d_}", "imageID": f"{image}@{d_}", "ready": ready, "restartCount": restarts}

    return {"metadata": {"name": "ergon-1", "uid": uid},
            "status": {"initContainerStatuses": [c("migrate")],
                       "containerStatuses": [c("web"), c("tls", "docker.io/library/caddy", "sha256:" + "c" * 64), c("worker")]}}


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
        status = codes.get(path, 200)
        doc = {"result": {"protocolVersion": "2025-11-25"}} if path == "/mcp" else {}
        return d.Response(status, {}, json.dumps(doc).encode())

    return get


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

    def deployer(self, codes: dict[str, int] | None = None, logs: str = "") -> d.Deployer:
        clock = Clock()
        return d.Deployer(self.cfg, self.store, FakeCluster(self.store, logs), d.Probe("https://app", "t", answers(codes or {})),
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

    def test_a_failed_smoke_puts_the_previous_pin_back(self) -> None:
        self.assertEqual(self.deployer({"/mcp": 401}).apply(), 1)
        self.assertEqual(d.read_pin(self.store.path.read_text(), IMAGE), OLD)
        self.assertEqual(len(self.store.commits), 2)
        self.assertIn("roll back ergon to 0.1.0", self.store.commits[1])
        self.assertIn("ROLLED BACK v0.2.0 -> v0.1.0", self.reports[-1])
        self.assertIn("the previous image runs again", self.reports[-1])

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

        problems, _ = d.window(C(), d.Probe("https://app", "t", answers({})), 60, 30, set(), clock.sleep, clock)
        self.assertIn("restarted", problems[0])

    def test_smoke_needs_a_token_for_mcp(self) -> None:
        self.assertEqual(d.Probe("https://app", "", answers({})).smoke(), ["MCP: no probe token given"])
        self.assertEqual(d.Probe("https://app", "t", answers({"/up": 503})).smoke(), ["GET /up: HTTP 503"])


if __name__ == "__main__":
    unittest.main()
