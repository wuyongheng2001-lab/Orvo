"""Exercise the workflow with real Git and deterministic CLI responses."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import orvo_cli as cli


def local_git(directory, *args, data=None, error="git failed"):
    result = subprocess.run(
        ["git", "-c", "core.autocrlf=false", "-c", "core.hooksPath=/dev/null", "-C", str(directory), *args],
        input=data, capture_output=True, env=cli.GIT_ENV, check=False,
    )
    if result.returncode:
        raise cli.Blocked(error + ": " + result.stderr.decode(errors="replace"))
    return result.stdout


def diff(before, after):
    return (
        "ORVO_PATCH_BEGIN\n"
        "diff --git a/counter.txt b/counter.txt\n"
        "--- a/counter.txt\n"
        "+++ b/counter.txt\n"
        "@@ -1 +1 @@\n"
        f"-{before}\n+{after}\nORVO_PATCH_END"
    )


@unittest.skipUnless(shutil.which("git"), "Git unavailable")
class WorkflowTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name)
        self.project = self.home / "project"
        self.project.mkdir()
        self.changes = self.project / "counter.txt"
        self.changes.write_bytes(b"1\n")
        (self.project / "notes.txt").write_bytes(b"original\n")
        local_git(self.project, "init", "--quiet")
        local_git(self.project, "add", ".")
        local_git(self.project, "-c", "user.name=Test", "-c", "user.email=test@example.test",
                  "commit", "--quiet", "--no-gpg-sign", "-m", "baseline")
        (self.project / "notes.txt").write_bytes(b"existing work\n")
        (self.project / "local.txt").write_bytes(b"untracked work\n")
        self.input = {"workspace": str(self.project), "prompt": "Fix the counter.",
                      "author": {"id": "codex"}, "reviewer": {"id": "codex"}}
        self.events = []
        self.phase_actions = {}
        cli.APPLY.clear()
        cli.STOP.clear()
        for key, value in (("REAL_HOME", self.home), ("git", local_git), ("event", self.record)):
            handle = patch.object(cli, key, value)
            handle.start()
            self.addCleanup(handle.stop)

    def record(self, phase, message, agent="", round_number=0):
        self.events.append(phase)
        if phase == "applying":
            cli.APPLY.set()
        if phase in self.phase_actions:
            self.phase_actions[phase]()

    def test_review_feedback_is_delivered_and_only_final_edits_are_applied(self):
        answers = iter([
            diff("1", "2"),
            'ORVO_REVIEW: {"verdict":"changes","summary":"Use 3 instead of 2."}',
            diff("2", "3"),
            'ORVO_REVIEW: {"verdict":"pass","summary":"Counter verified."}',
        ])
        prompts = []

        def answer(_area, project, _spec, prompt):
            prompts.append(prompt)
            self.assertEqual(self.changes.read_bytes(), b"1\n")
            self.assertEqual((project / "notes.txt").read_bytes(), b"existing work\n")
            return next(answers)

        with patch.object(cli, "agent_answer", answer):
            cli.workflow(self.input)
        self.assertIn("Use 3 instead of 2.", prompts[2])
        self.assertEqual(self.events, ["implementing", "reviewing", "review_result", "revising",
                                       "reviewing", "review_result", "applying", "completed"])
        self.assertEqual(self.changes.read_bytes(), b"3\n")
        self.assertEqual((self.project / "notes.txt").read_bytes(), b"existing work\n")
        self.assertEqual((self.project / "local.txt").read_bytes(), b"untracked work\n")
        self.assertEqual(local_git(self.project, "diff", "--cached", "--name-only"), b"")

    def test_blocked_or_conflicting_review_does_not_write_back(self):
        answers = iter([diff("1", "2"), 'ORVO_REVIEW: {"verdict":"blocked","summary":"Login"}'])
        with patch.object(cli, "agent_answer", side_effect=lambda *_: next(answers)):
            with self.assertRaisesRegex(cli.Blocked, "Login"):
                cli.workflow(self.input)
        self.assertEqual(self.changes.read_bytes(), b"1\n")
        self.assertNotIn("applying", self.events)

        self.phase_actions["reviewing"] = lambda: self.changes.write_bytes(b"user edit\n")
        answers = iter([diff("1", "2"), 'ORVO_REVIEW: {"verdict":"pass","summary":"Reviewed"}'])
        with patch.object(cli, "agent_answer", side_effect=lambda *_: next(answers)):
            with self.assertRaises(cli.Blocked):
                cli.workflow(self.input)
        self.assertEqual(self.changes.read_bytes(), b"user edit\n")

    def router_input(self):
        providers = [{"id": agent, "name": agent.title(), "command": agent}
                     for agent in ("codex", "claude", "copilot")]
        return {**self.input, "leader": providers[0], "providers": providers,
                "history": [{"prompt": "Fix the counter.", "answer": "Which value?", "phase": "clarifying"}]}

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_leader_automatically_delegates_and_uses_follow_up_context(self, _which):
        answers = iter([
            'ORVO_ROUTE: {"action":"delegate","author":"claude","reviewer":"copilot","task":"Use value 3."}',
            diff("1", "2"),
            'ORVO_REVIEW: {"verdict":"changes","summary":"Use 3 instead of 2."}',
            diff("2", "3"),
            'ORVO_REVIEW: {"verdict":"pass","summary":"Counter verified."}',
        ])
        calls = []

        def answer(_area, _project, spec, prompt):
            calls.append((spec["id"], prompt))
            return next(answers)

        data = {**self.router_input(), "prompt": "Use 3."}
        with patch.object(cli, "agent_answer", answer):
            cli.workflow(data)
        self.assertEqual([name for name, _ in calls], ["codex", "claude", "copilot", "claude", "copilot"])
        self.assertIn("Which value?", calls[0][1])
        self.assertIn("Use value 3.", calls[1][1])
        self.assertIn("Use 3 instead of 2.", calls[3][1])
        self.assertEqual(self.events[:2], ["planning", "delegated"])
        self.assertEqual(self.changes.read_bytes(), b"3\n")

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_leader_can_answer_or_clarify_without_dispatch(self, _which):
        for workspace in ("", str(self.home)):
            for action, phase in [("reply", "completed"), ("clarify", "clarifying")]:
                with self.subTest(workspace=workspace, action=action):
                    self.events.clear()
                    with patch.object(cli, "agent_answer", return_value=f'ORVO_ROUTE: {{"action":"{action}","message":"Details?"}}') as answer:
                        cli.workflow({**self.router_input(), "workspace": workspace, "prompt": "你好"})
                    answer.assert_called_once()
                    self.assertEqual(self.events, ["planning", phase])
                    self.assertEqual(self.changes.read_bytes(), b"1\n")
                    self.assertFalse((self.home / ".git").exists())

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_delegation_checks_for_a_project_before_opening_worker_clis(self, _which):
        plan = 'ORVO_ROUTE: {"action":"delegate","author":"claude","reviewer":"copilot","task":"Fix it."}'
        for workspace, message in (("", "选择已共享的 Git 仓库"), (str(self.home), "无法作为 Git 仓库打开")):
            with self.subTest(workspace=workspace):
                with patch.object(cli, "agent_answer", return_value=plan) as answer:
                    with self.assertRaisesRegex(cli.Blocked, message):
                        cli.workflow({**self.router_input(), "workspace": workspace})
                answer.assert_called_once()
                self.assertEqual(self.changes.read_bytes(), b"1\n")

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_invalid_routes_are_retried_then_blocked_before_editing(self, _which):
        response = 'ORVO_ROUTE: {"action":"delegate","author":"unregistered","reviewer":"copilot","task":"Edit"}'
        with patch.object(cli, "agent_answer", return_value=response) as answer:
            with self.assertRaises(cli.Blocked):
                cli.workflow(self.router_input())
        self.assertEqual(answer.call_count, 2)
        self.assertNotIn("implementing", self.events)
        self.assertEqual(self.changes.read_bytes(), b"1\n")


class ProviderTests(unittest.TestCase):
    def test_two_installed_agents_can_split_work_with_the_lead(self):
        available = {"codex": {"id": "codex"}, "claude": {"id": "claude"}}
        plan = 'ORVO_ROUTE: {"action":"delegate","author":"codex","reviewer":"claude","task":"Fix the counter."}'
        self.assertEqual(cli.route_from(plan, available, "codex"),
                         ("delegate", "Fix the counter.", available["codex"], available["claude"]))
        with self.assertRaises(cli.Blocked):
            cli.route_from(plan.replace('"reviewer":"claude"', '"reviewer":"codex"'), available, "codex")

    def test_adapters_cover_every_registered_cli(self):
        ids = os.environ.get("ORVO_CLI_test_providers")
        self.assertEqual(set(cli.ADAPTERS), set(cli.CONFIGS))
        if ids:
            self.assertEqual(set(cli.ADAPTERS), set(ids.split(",")))


if __name__ == "__main__":
    unittest.main()
