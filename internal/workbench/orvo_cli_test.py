"""Exercise the workflow with real Git and deterministic CLI responses."""
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import MagicMock, patch

import orvo_cli as cli
import orvo_cli_models as catalogs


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
        self.member_events = []
        self.mentions = []
        self.phase_actions = {}
        cli.APPLY.clear()
        cli.STOP.clear()
        for key, value in (("REAL_HOME", self.home), ("git", local_git), ("event", self.record)):
            handle = patch.object(cli, key, value)
            handle.start()
            self.addCleanup(handle.stop)

    def record(self, phase, message, agent="", round_number=0, speaker=None, recipient=""):
        self.events.append(phase)
        if speaker:
            self.member_events.append((phase, speaker["member"], message))
        if recipient:
            self.mentions.append((phase, speaker["member"], recipient))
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

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_same_cli_models_receive_same_group_decision_and_keep_distinct_roles(self, _which):
        lead = {"id": "codex", "name": "Codex", "command": "codex", "member": "lead", "model": "gpt-main"}
        author = {"id": "claude", "name": "Claude", "command": "claude", "member": "impl", "model": "sonnet"}
        reviewer = {**author, "member": "review", "model": "opus"}
        group = {"name": "Project chat", "notes": "Preserve the input ordering.",
                 "history": [{"id": "turn-a", "prompt": "Scope is counter.txt only.", "replies": []}]}
        request = {**self.input, "leader": lead, "providers": [lead, author, reviewer], "group": group}
        answers = iter([
            'ORVO_ROUTE: {"action":"delegate","author":"impl","reviewer":"review","task":"Adjust the counter."}',
            diff("1", "2"),
            'ORVO_REVIEW: {"verdict":"changes","summary":"Use the value 3."}',
            diff("2", "3"),
            'ORVO_REVIEW: {"verdict":"pass","summary":"Done."}',
        ])
        with patch.object(cli, "agent_answer", side_effect=lambda *_, **_options: next(answers)) as run:
            cli.workflow(request)
        self.assertEqual([call.args[2]["model"] for call in run.call_args_list],
                         ["gpt-main", "sonnet", "opus", "sonnet", "opus"])
        for call in run.call_args_list:
            self.assertIn("Preserve the input ordering.", call.args[3])
            self.assertIn("Scope is counter.txt only.", call.args[3])
        self.assertIn("Use the value 3.", run.call_args_list[3].args[3])
        self.assertEqual(self.changes.read_bytes(), b"3\n")

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_group_specialists_ask_and_handoff_then_successor_revises(self, _which):
        data = self.router_input()
        lead, claude, codex_reviewer = data["providers"]
        lead = {**lead, "member": "lead"}
        author = {**claude, "member": "author", "model": "sonnet", "strengths": "Backend changes"}
        successor = {**claude, "member": "successor", "model": "opus", "strengths": "Frontend implementation"}
        advisor = {**claude, "member": "advisor", "model": "haiku", "strengths": "Plan design"}
        reviewer = {**codex_reviewer, "member": "reviewer", "strengths": "Acceptance checks"}
        data.update(leader=lead, providers=[lead, author, successor, advisor, reviewer],
                    group={"name": "Team", "notes": "Keep saved preferences."})
        calls = []
        steps = iter([
            ("lead", "Frontend implementation", b"1\n", 'ORVO_ROUTE: {"action":"delegate",'
             '"author":"author","reviewer":"reviewer","advisors":["advisor"],'
             '"focus":{"advisor":"Check existing values","author":"Fix the integration",'
             '"reviewer":"Verify the final value"},"task":"Make one narrow change"}'),
            ("advisor", "Check existing values", b"1\n", "Keep the existing output format."),
            ("author", "Keep the existing output format.", b"1\n",
             'ORVO_COLLAB: {"action":"ask","member":"advisor","message":"Which value should stay compatible?"}'),
            ("advisor", "Which value should stay compatible?", b"1\n", "Keep 4 as the final value."),
            ("author", "Keep 4 as the final value.", b"1\n", diff("1", "2") +
             '\nORVO_COLLAB: {"action":"handoff","member":"successor","message":"Partial fix is in counter.txt. Finish the displayed value."}'),
            ("successor", "Finish the displayed value.", b"2\n", diff("2", "3")),
            ("reviewer", "Verify the final value", b"3\n",
             'ORVO_REVIEW: {"verdict":"changes","summary":"Set the final value to 4."}'),
            ("successor", "Set the final value to 4.", b"3\n", diff("3", "4")),
            ("reviewer", "Keep saved preferences.", b"4\n",
             'ORVO_REVIEW: {"verdict":"pass","summary":"Verified value and format."}'),
        ])

        def answer(_area, project, spec, prompt, **_options):
            member, relevant_context, value, response = next(steps)
            self.assertEqual(member, spec["member"])
            self.assertIn(relevant_context, prompt)
            self.assertIn(data["prompt"], prompt)
            self.assertEqual(self.changes.read_bytes(), b"1\n")
            if member != "lead":
                calls.append(project)
                self.assertEqual((project / "counter.txt").read_bytes(), value)
            return response

        with patch.object(cli, "agent_answer", side_effect=answer):
            cli.workflow(data)
        self.assertIsNone(next(steps, None))
        self.assertEqual(len(set(calls)), 1)
        self.assertEqual(self.changes.read_bytes(), b"4\n")
        self.assertEqual(self.events[-2:], ["applying", "completed"])
        self.assertEqual(self.mentions, [("peer_question", "author", "Claude · haiku"),
                                        ("peer_answer", "advisor", "Claude · sonnet"),
                                        ("handoff", "author", "Claude · opus")])

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_peer_requests_are_limited_to_available_group_members_and_distinct_roles(self, _which):
        data = self.router_input()
        data.update(group={"name": "Team"})
        requester, reviewer = data["providers"][:2]
        collaboration = cli.GroupCollaboration(self.home, self.project, data, "Shared task", {})
        choices = [
            '{"action":"ask","member":"outside","message":"Ask outside this group"}',
            '{"action":"ask","member":"codex","message":"Echo to self"}',
            '{"action":"handoff","member":"claude","message":"Replace independent review"}',
        ]
        for choice in choices:
            with self.subTest(choice=choice), patch.object(cli, "agent_answer", side_effect=[
                "ORVO_COLLAB: " + choice, "Finished with the available evidence.",
            ]) as run:
                answer, transfer = collaboration.respond(requester, "Work", handoff_to=["copilot"])
                self.assertIsNone(transfer)
                self.assertEqual(answer, "Finished with the available evidence.")
                self.assertEqual([call.args[2] for call in run.call_args_list], [requester, requester])
        with patch.object(cli, "agent_answer", return_value="@Claude is shown as plain text.") as run:
            answer, _ = collaboration.respond(reviewer, "Answer")
            self.assertTrue(answer.startswith("@Claude"))
            run.assert_called_once()

    def test_group_broadcast_attempts_every_member_and_bypasses_host_routing(self):
        first = {"id": "claude", "name": "Claude", "command": "claude", "member": "a", "model": "sonnet"}
        second = {**first, "member": "b", "model": "opus"}
        host = {"id": "codex", "name": "Codex", "command": "codex", "member": "lead", "model": "gpt-main"}
        data = {**self.input, "leader": host, "providers": [host, first, second],
                "group": {"name": "Project chat", "target": "all", "notes": "Retain the unit labels."}}

        def answer(_area, _project, spec, prompt, **_options):
            if "ORVO_ROUTE" in prompt:
                return '{"action":"broadcast"}'
            if spec["member"] == "a":
                raise cli.Blocked("Login required")
            return "Reply from " + spec["member"]

        for target, expected_calls in (("all", 3), ("", 4)):
            with self.subTest(target=target):
                self.events.clear()
                self.member_events.clear()
                with patch.object(cli, "agent_answer", side_effect=answer) as run, \
                        patch.object(cli.shutil, "which", side_effect=lambda command, **_: command):
                    cli.workflow({**data, "group": {**data["group"], "target": target}})
                self.assertEqual(run.call_count, expected_calls)
                replies = [call for call in run.call_args_list if "ORVO_ROUTE" not in call.args[3]]
                self.assertCountEqual([call.args[2]["member"] for call in replies], ["a", "b", "lead"])
                self.assertEqual(len({call.args[3].split("Group context:\n")[1] for call in replies}), 1)
                self.assertEqual(self.events[-1], "completed")
                self.assertIn(("member_reply", "lead", "Reply from lead"), self.member_events)
                self.assertIn(("member_unavailable", "a", "Login required"), self.member_events)

        with patch.object(cli, "agent_answer", return_value="Direct answer") as run:
            cli.workflow({**data, "group": {**data["group"], "target": "b"}})
        run.assert_called_once()
        self.assertEqual(run.call_args.args[2]["model"], "opus")
        self.assertIn("Retain the unit labels.", run.call_args.args[3])

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_group_plain_reply_finishes_without_a_second_model_call(self, _which):
        data = {**self.router_input(), "prompt": "你好", "group": {"name": "Chat"}}
        with patch.object(cli, "agent_answer", return_value="你好，有什么要一起讨论的？") as run:
            cli.workflow(data)
        self.assertEqual(self.events, ["planning", "completed"])
        self.assertEqual(run.call_count, 1)
        self.assertEqual(run.call_args.kwargs["timeout"], 75)

    @patch.object(cli.shutil, "which", side_effect=lambda command, **_: command)
    def test_group_invalid_routing_has_a_short_recovery_budget(self, _which):
        data = {**self.router_input(), "group": {"name": "Chat"}}
        with patch.object(cli, "agent_answer", return_value="ORVO_ROUTE: {invalid}") as run:
            with self.assertRaises(cli.InvalidRoute):
                cli.workflow(data)
        self.assertEqual([call.kwargs["timeout"] for call in run.call_args_list], [75, 25])


class ProviderTests(unittest.TestCase):
    @unittest.skipUnless(os.name == "posix", "Guest resolver symlinks are tested on Linux")
    def test_sandbox_restores_only_the_resolver_file_hidden_by_run_mount(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            runtime = root / "run"
            runtime.mkdir()
            resolver = root / "resolv.conf"
            stub = runtime / "stub-resolv.conf"
            stub.write_text("nameserver 127.0.0.53\n", encoding="utf-8")
            runtime_link = runtime / "host-resolv.conf"
            runtime_link.symlink_to(stub.name)
            resolver.symlink_to(Path("run") / runtime_link.name)
            self.assertEqual(cli.sandbox_resolver_mount(resolver, runtime),
                             ["--ro-bind-try", str(stub), str(runtime_link)])
            self.assertEqual(cli.sandbox_resolver_mount(root / "missing.conf", runtime), [])
            ordinary = root / "ordinary.conf"
            ordinary.write_text("nameserver 127.0.0.1\n", encoding="utf-8")
            self.assertEqual(cli.sandbox_resolver_mount(ordinary, runtime), [])

    def test_copilot_catalog_requests_account_models_without_opening_a_session(self):
        reply = json.dumps({"id": 1, "result": {"models": [{"id": "auto", "name": "Auto"}]}}).encode()
        process = MagicMock()
        process.__enter__.return_value = process
        process.stdout = io.BytesIO(f"Content-Length: {len(reply)}\r\n\r\n".encode() + reply)
        with patch.object(catalogs.subprocess, "Popen", return_value=process) as start:
            self.assertEqual(catalogs.copilot_models("copilot", {}, "/tmp"), [{"id": "auto", "label": "Auto"}])
        self.assertEqual(start.call_args.args[0], ["copilot", "--headless", "--stdio"])
        header, request = process.stdin.write.call_args.args[0].split(b"\r\n\r\n", 1)
        self.assertEqual(header, f"Content-Length: {len(request)}".encode())
        self.assertEqual(json.loads(request)["method"], "models.list")

    def test_host_can_join_a_discussion_when_addressed_as_a_member(self):
        available = {"lead": {"id": "codex", "model": "gpt-6.2-sol"},
                     "second": {"id": "codex", "model": "gpt-6.2-astra"}}
        plan = 'ORVO_ROUTE: {"action":"consult","members":["lead","second"],"task":"成语接龙"}'
        action, task, speakers, _ = cli.route_from(plan, available, "lead", group=True)
        self.assertEqual((action, task, speakers), ("consult", "成语接龙", list(available.values())))
        with self.assertRaises(cli.InvalidRoute):
            cli.route_from(plan.replace('"second"', '"outside"'), available, "lead", group=True)

    def test_route_accepts_multiline_json_and_fenced_control_payloads(self):
        body = '{\n  "action": "reply",\n  "message": "Hello"\n}'
        for answer in (body, "ORVO_ROUTE: " + body, "```json\n" + body + "\n```",
                       "```json\nORVO_ROUTE: " + body + "\n```",
                       "ORVO_ROUTE: ```json\n" + body + "\n```"):
            with self.subTest(answer=answer):
                self.assertEqual(cli.route_from(answer, {}, "codex", group=True), ("reply", "Hello", None, None))

    def test_model_flags_preserve_cli_argument_order(self):
        env = {}
        self.assertEqual(cli.agent_command("codex", "codex", "gpt-example", env),
                         ["codex", "--ask-for-approval", "never", "exec", "--model", "gpt-example", "--sandbox", "read-only", "--", "-"])
        self.assertEqual(cli.agent_command("claude", "claude", "opus", env)[:3], ["claude", "--model", "opus"])
        cli.agent_command("vibe", "vibe", "mistral-large", env)
        self.assertEqual(env["VIBE_ACTIVE_MODEL"], "mistral-large")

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
