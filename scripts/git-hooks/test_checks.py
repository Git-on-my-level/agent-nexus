"""Regression coverage for Git selection and non-mutating contract drift checks."""

import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location("checks", Path(__file__).with_name("checks.py"))
checks = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checks)
FAST_TIER_GO_TIMEOUT = checks.FAST_TIER_GO_TIMEOUT
PUSH_HOOK = Path(__file__).with_name("pre-push").resolve()


class RepoTest(unittest.TestCase):
    def setUp(self):
        clean_env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        clean_env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull)
        env_patch = patch.dict(os.environ, clean_env, clear=True)
        env_patch.start()
        self.addCleanup(env_patch.stop)
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.patch = patch.object(checks, "ROOT", self.root)
        self.patch.start()
        self.addCleanup(self.patch.stop)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "Hook tests")
        self.git("config", "user.email", "hooks@example.test")
        self.git("config", "commit.gpgsign", "false")
        self.git("config", "core.hooksPath", "/dev/null")
        self.write("core/a.go", "package core\n")
        self.git("add", ".")
        self.git("commit", "-qm", "base")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def git(self, *args):
        env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull)
        return subprocess.check_output(["git", *args], cwd=self.root, stderr=subprocess.PIPE, env=env)

    def write(self, path, content):
        file = self.root / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(content)

    def test_commits_staged_unstaged_untracked_and_ignored(self):
        self.write("cli/a.go", "package cli\n")
        self.git("add", ".")
        self.git("commit", "-qm", "cli")
        self.write("core/a.go", "package changed\n")
        self.git("add", "core/a.go")
        self.write("mcp/new file.go", "package mcp\n")
        self.write(".gitignore", "ignored/\n")
        self.write("ignored/web-ui/new.js", "ignored")
        changed = checks.changed_paths("fast")
        self.assertEqual(checks.selected_modules(changed), {"core", "cli", "mcp"})
        self.assertIn("mcp/new file.go", changed)
        self.assertNotIn("ignored/web-ui/new.js", changed)
        self.assertEqual(checks.changed_paths("static"), {"core/a.go"})

    def test_merge_base_keeps_branch_changes_after_main_advances(self):
        self.git("checkout", "-qb", "feature")
        self.write("cli/a.go", "package cli\n")
        self.git("add", ".")
        self.git("commit", "-qm", "feature")
        self.git("checkout", "-q", "main")
        self.write("mcp/a.go", "package mcp\n")
        self.git("add", ".")
        self.git("commit", "-qm", "new main")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")
        self.git("checkout", "-q", "feature")
        self.assertEqual(checks.selected_modules(checks.changed_paths("fast")), {"cli"})

    def test_cross_module_rename_checks_both_sides(self):
        (self.root / "mcp").mkdir()
        self.git("mv", "core/a.go", "mcp/a.go")
        self.assertEqual(checks.selected_modules(checks.changed_paths("fast")), {"core", "mcp"})

    def test_opposing_staged_and_unstaged_changes_do_not_cancel(self):
        self.write("core/a.go", "package staged\n")
        self.git("add", "core/a.go")
        self.write("core/a.go", "package core\n")
        self.assertEqual(checks.selected_modules(checks.changed_paths("fast")), {"core"})
        with self.assertRaisesRegex(RuntimeError, "staged snapshot"):
            checks.static_checks(checks.changed_paths("static"))

    def test_untracked_build_input_cannot_mask_staged_type_error(self):
        self.write("core/a.go", "package core\nfunc A() { B() }\n")
        self.git("add", "core/a.go")
        self.write("core/helper.go", "package core\nfunc B() {}\n")
        with self.assertRaisesRegex(RuntimeError, "core/helper.go"):
            checks.static_checks(checks.changed_paths("static"))

    def test_gitignored_go_source_cannot_mask_staged_type_error(self):
        self.write("core/a.go", "package core\nfunc A() { B() }\n")
        self.write(".gitignore", "core/helper.go\n")
        self.git("add", "core/a.go", ".gitignore")
        self.write("core/helper.go", "package core\nfunc B() {}\n")
        with self.assertRaisesRegex(RuntimeError, "core/helper.go"):
            checks.static_checks(checks.changed_paths("static"))

    def test_shared_changes_and_missing_base_are_conservative(self):
        for path in ("Makefile", "scripts/git-hooks/checks.py", "contracts/anx-schema.yaml", "pnpm-lock.yaml",
                     "core/cmd/contract-gen/main.go", "core/cmd/route-inventory/main.go"):
            self.assertEqual(checks.selected_modules({path}), set(checks.MODULES))
        self.git("update-ref", "-d", "refs/remotes/origin/main")
        # Fallback must include every module even if a module has no tracked files yet.
        self.assertEqual(checks.selected_modules(checks.changed_paths("fast")), set(checks.MODULES))
        with self.assertRaises(subprocess.CalledProcessError):
            checks.changed_paths("fast", base="nonexistent")

    def test_docs_only_do_not_run_suites(self):
        self.assertEqual(checks.selected_modules({"AGENTS.md", "docs/architecture/example.md"}), set())

    def write_local_module_fixture(self):
        """Local modules linked the way the real repo links them: `core`
        requires and replaces ../tests/channels (a test-only import), and a
        stand-alone tools module nothing depends on."""
        self.git("rm", "-q", "core/a.go")
        self.write("core/go.mod",
                   "module fake\n\ngo 1.21\n\nrequire local/test-channels v0.0.0\n\n"
                   "replace local/test-channels => ../tests/channels\n")
        self.write("core/internal/example/example.go", "package example\n\nvar Example int\n")
        self.write("core/internal/example/channels_e2e_test.go",
                   "package example\n\nimport (\n\t\"testing\"\n\n\tchannels \"local/test-channels\"\n)\n\n"
                   "func TestChannels(t *testing.T) { channels.Telegram() }\n")
        self.write("core/internal/server/server.go",
                   "package server\n\nimport \"fake/internal/example\"\n\nvar _ = example.Example\n")
        self.write("tests/channels/go.mod", "module local/test-channels\n\ngo 1.21\n")
        self.write("tests/channels/telegram.go", "package channels\n\nfunc Telegram() {}\n")
        self.write("tests/channels/fake_test.go",
                   "package channels\n\nimport \"testing\"\n\nfunc TestFake(t *testing.T) {}\n")
        self.write("tools/recorder/go.mod", "module local/recorder\n\ngo 1.21\n")
        self.write("tools/recorder/rec.go", "package recorder\n\nfunc Record() {}\n")
        self.git("add", ".")
        self.git("commit", "-qm", "local modules")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def test_a_changed_local_module_selects_itself_and_its_dependents(self):
        self.write_local_module_fixture()
        # The module's own suite, the dependent module, and nothing else.
        self.assertEqual(checks.selected_modules({"tests/channels/telegram.go"}),
                         {"tests/channels", "core"})
        self.assertEqual(checks.selected_modules({"tools/recorder/rec.go"}),
                         {"tools/recorder"})
        # Fan-out covers every discovered module, not only the product four.
        self.assertEqual(checks.selected_modules({"Makefile"}),
                         set(checks.MODULES) | {"tests/channels", "tools/recorder"})

    def test_a_local_module_change_runs_its_importers_within_the_dependent(self):
        self.write_local_module_fixture()
        # Inside core, the replaced module behaves like a changed package: the
        # packages that import it (test imports included) run, then their
        # dependents -- never the whole dependent module, never nothing.
        self.assertEqual(checks.go_affected("core", {"tests/channels/telegram.go"}),
                         (["./internal/example"], ["./internal/server"]))
        # The changed module's own suite runs in its own directory.
        self.assertEqual(checks.go_affected("tests/channels", {"tests/channels/telegram.go"}),
                         (["./."], []))

    def test_a_local_module_change_runs_both_module_suites_at_push(self):
        self.write_local_module_fixture()
        started, start = self.fake_dependents(0)
        with patch.object(checks, "run") as run, patch.object(checks, "start", start):
            checks.fast_tests({"tests/channels/telegram.go"}, "abc123")
        runs = [(call.args, call.kwargs.get("cwd")) for call in run.call_args_list]
        self.assertIn((("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./internal/example"), self.root / "core"), runs)
        self.assertIn((("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./."), self.root / "tests" / "channels"), runs)
        self.assertEqual(started.argv, ("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./internal/server"))

    def test_commit_time_vet_covers_local_modules_and_their_dependents(self):
        self.write_local_module_fixture()
        self.write("tests/channels/telegram.go",
                   "package channels\n\nfunc Telegram() { _ = 1 }\n")
        self.git("add", ".")
        with patch.object(checks, "run") as run, patch.object(checks, "contract_drift"), \
                patch.object(checks, "route_notice"):
            checks.static_checks(checks.changed_paths("static"))
        vetted = {call.kwargs.get("cwd") for call in run.call_args_list
                  if call.args == ("go", "vet", "./...")}
        self.assertIn(self.root / "tests/channels", vetted)
        self.assertIn(self.root / "core", vetted)

    def test_legibility_guards_run_at_commit_and_fail_last(self):
        self.write("core/a.go", "package core\n")
        self.git("add", "core/a.go")
        with patch.object(checks, "run") as run, patch.object(checks, "contract_drift"), \
                patch.object(checks, "route_notice"):
            checks.static_checks(checks.changed_paths("static"))
        commands = [call.args for call in run.call_args_list]
        guards = [c for c in commands if c[:2] == ("python3", "-B") and c[2].startswith(
            ("scripts/check-file-sizes.py", "scripts/gen-map.py", "scripts/check-agent-guides.py"))]
        # All three guards run, after every other check and before contract
        # drift, so their failure message is the last thing shown.
        self.assertEqual([c[2] for c in guards],
                         ["scripts/check-file-sizes.py", "scripts/gen-map.py",
                          "scripts/check-agent-guides.py"])
        self.assertEqual(commands[-1], ("python3", "-B", "scripts/check-agent-guides.py"))

    def test_untracked_files_in_a_local_module_cannot_mask_staged_errors(self):
        self.write_local_module_fixture()
        self.write("tests/channels/telegram.go",
                   "package channels\n\nfunc Telegram() { _ = 1 }\n")
        self.git("add", ".")
        self.write("tests/channels/helper.go", "package channels\n\nfunc Helper() {}\n")
        with patch.object(checks, "run"), patch.object(checks, "contract_drift"), \
                patch.object(checks, "route_notice"):
            with self.assertRaisesRegex(RuntimeError, "tests/channels/helper.go"):
                checks.static_checks(checks.changed_paths("static"))

    def root_package_graph(self, module):
        """Single package at the module root, matching this fixture's layout."""
        path = module + "/root"
        return {".": path}, {path: set()}, {path}

    def fast_commands(self, changed, base=None):
        with patch.object(checks, "run") as run, \
                patch.object(checks, "go_package_graph", self.root_package_graph):
            checks.fast_tests(changed, base)
        return [call.args for call in run.call_args_list]

    def test_fast_commands_exclude_browsers_and_real_binary_integration(self):
        commands = self.fast_commands({"core/a.go", "cli/a.go", "mcp/a.go", "web-ui/a.js"})
        self.assertEqual(commands.count(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./.")), 3)
        self.assertIn(("pnpm", "-C", "web-ui", "run", "test:unit"), commands)
        self.assertFalse(any("playwright" in str(c) or "integration" in str(c) for c in commands))

    def test_shared_and_unattributable_changes_still_run_whole_modules(self):
        for path in ("core/go.mod", "core/scripts/dev", "Makefile"):
            self.assertIn(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./..."), self.fast_commands({path}),
                          f"{path} must widen to the whole module")
        # Selected for a reason outside the module (VERSION feeds cli's build info).
        self.assertIn(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./..."), self.fast_commands({"VERSION"}))

    def test_prepush_contract_and_hook_changes_keep_focused_checks(self):
        changed = {"contracts/visualreport/chart.go", "scripts/git-hooks/checks.py",
                   "web-ui/src/lib/visualReportCharts.js", "Makefile"}
        # Contract changes also format-check reviewlinks. The fixture is not a
        # checkout, so give that direct gofmt call a real directory.
        self.write("contracts/reviewlinks/doc.go", "package reviewlinks\n")
        with patch.object(checks, "run") as run, patch.object(checks, "contract_drift") as drift, \
                patch.object(checks, "go_module_dirs", return_value=["core", "cli",
                                                                       "contracts/visualreport"]), \
                patch.object(checks, "go_fast_tests") as go_fast, \
                patch.object(checks, "ui_fast_tests") as ui:
            checks.fast_tests(changed, "base", prepush=True)
        go_fast.assert_not_called()
        ui.assert_called_once_with(changed, False, "base")
        drift.assert_called_once()
        self.assertTrue(any(call.kwargs.get("cwd") == self.root / "contracts/visualreport"
                            for call in run.call_args_list))
        self.assertFalse(any(call.kwargs.get("cwd") == self.root / "core"
                             for call in run.call_args_list))
        self.assertTrue(any("scripts/git-hooks" in call.args for call in run.call_args_list))

    def test_prepush_runs_direct_non_core_packages_without_reverse_dependencies(self):
        with patch.object(checks, "run") as run, \
                patch.object(checks, "go_module_dirs", return_value=["core", "cli"]), \
                patch.object(checks, "go_affected", return_value=(["./leaf"], ["./importer"])):
            checks.fast_tests({"core/a.go", "cli/a.go"}, "base", prepush=True)
        run.assert_called_once_with("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./leaf",
                                    cwd=self.root / "cli", slot="tests")

    def test_prepush_explains_module_wide_and_version_deferrals(self):
        for changed in ({"cli/go.mod"}, {"VERSION"}):
            with self.subTest(changed=changed), \
                    patch.object(checks, "go_module_dirs", return_value=["cli"]), \
                    patch.object(checks, "run") as run, \
                    patch.object(sys, "stdout", new_callable=io.StringIO) as output:
                checks.fast_tests(changed, "base", prepush=True)
            self.assertIn("cli: broad Go checks deferred", output.getvalue())
            run.assert_not_called()

    def test_prepush_defaults_to_the_focused_suite(self):
        with patch.dict(os.environ, {"ANX_PREPUSH_FULL": ""}), \
                patch.object(sys, "argv", ["checks.py", "prepush"]), \
                patch.object(checks, "fast_tests") as fast:
            checks.main()
        self.assertTrue(fast.call_args.kwargs["prepush"])

    def test_prepush_full_override_uses_the_wider_local_suite(self):
        with patch.dict(os.environ, {"ANX_PREPUSH_FULL": "1"}), \
                patch.object(sys, "argv", ["checks.py", "prepush"]), \
                patch.object(checks, "fast_tests") as fast:
            checks.main()
        self.assertFalse(fast.call_args.kwargs["prepush"])

    def test_module_docs_run_no_suite(self):
        self.write_go_module()
        with patch.object(checks, "run") as run:
            checks.fast_tests({"core/AGENTS.md", "core/docs/runbook.md"})
        self.assertEqual(run.call_args_list, [])

    def test_legibility_guard_changes_run_their_tests_at_push(self):
        commands = self.fast_commands({"scripts/check-file-sizes.py"})
        self.assertIn(("python3", "-B", "-m", "unittest", "scripts/tests/test_check_file_sizes.py",
                       "scripts/tests/test_gen_map.py", "scripts/tests/test_check_agent_guides.py"),
                      commands)
        self.assertIn(("bash", "scripts/tests/test_agent_freshness.sh"), commands)
        # Nothing else in the repo selects a module for a scripts-only change.
        self.assertFalse(any(c[:2] == ("go", "test") for c in commands))

    def test_ui_runs_related_tests_only_for_attributable_changes(self):
        related = ("pnpm", "-C", "web-ui", "exec", "vitest", "run", "--changed", "abc123",
                   "--passWithNoTests")
        whole = ("pnpm", "-C", "web-ui", "run", "test:unit")
        with patch.object(checks, "ui_source_scanning_tests", lambda: ["tests/unit/guard.test.js"]):
            commands = self.fast_commands({"web-ui/src/lib/a.js"}, "abc123")
        self.assertIn(related, commands)
        # No module graph relates a disk-scanning guard to a change; run it anyway.
        self.assertIn(("pnpm", "-C", "web-ui", "exec", "vitest", "run",
                       "tests/unit/guard.test.js"), commands)
        # No merge base, shared UI roots and repo-wide fan-out keep the full suite.
        self.assertIn(whole, self.fast_commands({"web-ui/src/lib/a.js"}))
        self.assertNotIn(related, self.fast_commands({"web-ui/src/lib/a.js"}))
        self.assertIn(whole, self.fast_commands({"web-ui/vitest.config.js"}, "abc123"))
        self.assertIn(whole, self.fast_commands({"web-ui/tests/mocks/app-stores.js"}, "abc123"))
        self.assertIn(whole, self.fast_commands({"pnpm-lock.yaml"}, "abc123"))

    def test_untracked_web_ui_work_widens_to_the_whole_unit_suite(self):
        # `vitest --changed` reads git's diff, which never lists untracked
        # paths, and --passWithNoTests would hide the empty selection.
        related = ("pnpm", "-C", "web-ui", "exec", "vitest", "run", "--changed", "abc123",
                   "--passWithNoTests")
        whole = ("pnpm", "-C", "web-ui", "run", "test:unit")
        self.write("web-ui/src/lib/new.js", "export {}\n")
        with patch.object(checks, "ui_source_scanning_tests", lambda: []):
            commands = self.fast_commands({"web-ui/src/lib/a.js"}, "abc123")
        self.assertIn(whole, commands)
        self.assertNotIn(related, commands)

    def test_the_fast_tier_bases_selection_on_the_merge_base(self):
        self.write_go_module()
        self.git("checkout", "-qb", "topic")
        self.write("web-ui/src/lib/a.js", "export {}\n")
        self.git("add", ".")
        self.git("commit", "-qm", "ui work")
        self.git("checkout", "-q", "main")
        self.write("mcp/a.go", "package mcp\n")
        self.git("add", ".")
        self.git("commit", "-qm", "main advances")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")
        self.git("checkout", "-q", "topic")
        # Neither the branch tip nor main's tip: only their merge base.
        base = checks.merge_base()
        self.assertNotEqual(base, self.git("rev-parse", "HEAD").decode().strip())
        self.assertNotEqual(base, self.git("rev-parse", "origin/main").decode().strip())
        with patch.object(checks, "fast_tests") as fast_tests:
            with patch.object(sys, "argv", ["checks.py", "fast"]):
                checks.main()
        self.assertEqual(fast_tests.call_args.args[1], base)

    def test_env_flag_asks_for_every_package(self):
        self.write_go_module()
        self.write("core/internal/leaf/leaf.go", "package leaf\n\nfunc Leaf() int { return 2 }\n")
        with patch.dict(os.environ, {"ANX_PREPUSH_FULL": ""}), \
                patch.object(checks, "run") as run, \
                patch.object(checks, "go_package_graph", self.root_package_graph), \
                patch.object(sys, "argv", ["checks.py", "fast"]):
            checks.main()
            self.assertIn(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./."),
                          [call.args for call in run.call_args_list])
            self.assertNotIn(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./..."),
                             [call.args for call in run.call_args_list])
            run.reset_mock()
            with patch.dict(os.environ, {"ANX_PREPUSH_FULL": "1"}):
                checks.main()
        self.assertIn(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./..."),
                      [call.args for call in run.call_args_list])

    def test_heavy_phases_run_under_a_host_slot(self):
        self.write_go_module()
        started, factory = self.fake_dependents(0)
        with patch.object(checks, "run") as run, \
                patch.object(checks, "start", side_effect=factory) as start, \
                patch.object(checks, "ui_source_scanning_tests", lambda: ["tests/unit/guard.test.js"]):
            checks.fast_tests({"core/internal/leaf/leaf.go", "web-ui/src/lib/a.js",
                               "scripts/e2e-smoke"}, "abc123")
        slotted, unslotted = [], []
        for call in run.call_args_list:
            (slotted if call.kwargs.get("slot") == "tests" else unslotted).append(call.args)
        # Go tests, Vitest phases and the e2e lifecycle take a slot...
        self.assertIn(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./internal/leaf"), slotted)
        self.assertTrue(any(argv[:3] == ("pnpm", "-C", "web-ui") and "vitest" in argv
                            for argv in slotted))
        self.assertIn(("bash", "scripts/tests/test_e2e_smoke_lifecycle.sh"), slotted)
        self.assertEqual(start.call_args.kwargs.get("slot"), "tests")
        # ...while unit-test discovery never does.
        self.assertTrue(any(argv[:3] == ("python3", "-B", "-m") for argv in unslotted))

    def test_run_wraps_slotted_commands_with_the_slot_wrapper(self):
        stub = self.root / "scripts" / "slot"
        stub.parent.mkdir(parents=True, exist_ok=True)
        record = self.root / "recorded.json"
        stub.write_text("#!/usr/bin/env python3\n"
                        "import json, os, pathlib, sys\n"
                        "pathlib.Path(os.environ['RECORD']).write_text(json.dumps(sys.argv[1:]))\n")
        stub.chmod(0o755)
        with patch("sys.stdout", new_callable=io.StringIO):
            checks.run("true", extra_env={"RECORD": str(record)}, slot="tests")
        self.assertEqual(json.loads(record.read_text()), ["run", "tests", "--", "true"])
        stub.unlink()
        with self.assertRaisesRegex(RuntimeError, "scripts/slot"):
            checks.run("true", slot="tests")

    def write_go_module(self):
        # Like the real modules, the module root holds no package of its own.
        self.git("rm", "-q", "core/a.go")
        self.write("core/go.mod", "module fake\n\ngo 1.21\n")
        self.write("core/internal/leaf/leaf.go", "package leaf\n\nfunc Leaf() int { return 1 }\n")
        self.write("core/internal/leaf/leaf_test.go",
                   "package leaf\n\nimport \"testing\"\n\nfunc TestLeaf(t *testing.T) { Leaf() }\n")
        self.write("core/internal/mid/mid.go",
                   "package mid\n\nimport \"fake/internal/leaf\"\n\nfunc Mid() int "
                   "{ return leaf.Leaf() }\n")
        self.write("core/internal/helper/helper.go", "package helper\n\nfunc Help() {}\n")
        # Only a test consumes mid and helper: test imports must count as edges.
        self.write("core/internal/top/top_test.go",
                   "package top_test\n\nimport (\n\t\"testing\"\n\n\t\"fake/internal/helper\"\n"
                   "\t\"fake/internal/mid\"\n)\n\nfunc TestTop(t *testing.T) "
                   "{ helper.Help(); mid.Mid() }\n")
        self.write("core/internal/unrelated/unrelated.go", "package unrelated\n")
        self.write("core/internal/leaf/testdata/fixture.json", "{}\n")
        self.write("core/internal/leaf/testdata/golden.txt", "golden\n")
        self.write("core/internal/leaf/README.md", "embedded\n")
        self.write("core/docs/runbook.md", "docs\n")
        self.git("add", ".")
        self.git("commit", "-qm", "go module")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def test_dependents_follow_imports_and_test_imports(self):
        self.write_go_module()
        self.assertEqual(checks.go_affected("core", {"core/internal/leaf/leaf.go"}),
                         (["./internal/leaf"], ["./internal/mid", "./internal/top"]))
        # A fixture belongs to the package whose directory encloses it.
        self.assertEqual(checks.go_affected("core", {"core/internal/leaf/testdata/fixture.json"}),
                         (["./internal/leaf"], ["./internal/mid", "./internal/top"]))
        # Test-only consumers are reached, and nothing unrelated is.
        self.assertEqual(checks.go_affected("core", {"core/internal/helper/helper.go"}),
                         (["./internal/helper"], ["./internal/top"]))
        self.assertEqual(checks.go_affected("core", {"core/internal/unrelated/unrelated.go"}),
                         (["./internal/unrelated"], []))
        # Golden files and embedded docs are build inputs of the package that
        # encloses them, whatever their suffix.
        for owned in ("core/internal/leaf/testdata/golden.txt", "core/internal/leaf/README.md"):
            self.assertEqual(checks.go_affected("core", {owned}),
                             (["./internal/leaf"], ["./internal/mid", "./internal/top"]), owned)
        # Documentation no package encloses runs nothing; anything else widens.
        self.assertEqual(checks.go_affected("core", {"core/docs/runbook.md"}), ([], []))
        self.assertIsNone(checks.go_affected("core", {"core/Dockerfile"}))
        self.assertIsNone(checks.go_affected("core", {"core/go.sum"}))

    def fake_dependents(self, returncode):
        class Started:
            pid = -12345

            def __init__(self):
                self.argv = None
                self.returncode = returncode
                self.output = io.BytesIO(b"ok  \tdependents\n")

            def wait(self):
                return self.returncode

        started = Started()

        def start(argv, **kwargs):
            started.argv = tuple(argv)
            return started

        return started, start

    def test_changed_packages_decide_the_result_before_dependents_are_reported(self):
        self.write_go_module()
        started, start = self.fake_dependents(0)
        with patch.object(checks, "run") as run, patch.object(checks, "start", start), \
                patch("sys.stdout", new_callable=io.StringIO) as out:
            checks.go_fast_tests("core", {"core/internal/leaf/leaf.go"}, False)
        self.assertEqual([call.args for call in run.call_args_list],
                         [("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./internal/leaf")])
        self.assertEqual(started.argv, ("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./internal/mid", "./internal/top"))
        self.assertIn("ok  \tdependents", out.getvalue())

    def test_a_pinned_package_parallelism_serializes_the_phases(self):
        self.write_go_module()
        started, start = self.fake_dependents(0)
        # CI pins -p=1 for core until its fixtures are confirmed parallel-safe;
        # two concurrent `go test` runs would double that cap.
        with patch.dict(os.environ, {"GOFLAGS": "-p=1"}), patch.object(checks, "run") as run, \
                patch.object(checks, "start", start), \
                patch("sys.stdout", new_callable=io.StringIO):
            checks.go_fast_tests("core", {"core/internal/leaf/leaf.go"}, False)
        self.assertEqual([call.args for call in run.call_args_list],
                         [("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./internal/leaf"),
                          ("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./internal/mid", "./internal/top")])
        self.assertIsNone(started.argv)
        for flags, expected in (("-p=1", "1"), ("-p 4", "4"), ("-mod=readonly -p=2", "2"),
                                ("-mod=readonly", None), ("", None)):
            with patch.dict(os.environ, {"GOFLAGS": flags}):
                self.assertEqual(checks.pinned_package_parallelism(), expected, flags)

    def test_a_failing_dependent_still_fails_the_run(self):
        self.write_go_module()
        started, start = self.fake_dependents(1)
        with patch.object(checks, "run"), patch.object(checks, "start", start), \
                patch("sys.stdout", new_callable=io.StringIO):
            with self.assertRaises(subprocess.CalledProcessError):
                checks.go_fast_tests("core", {"core/internal/leaf/leaf.go"}, False)

    def test_a_break_in_the_changed_package_terminates_the_dependents(self):
        self.write_go_module()
        started, start = self.fake_dependents(0)
        failure = subprocess.CalledProcessError(1, ("go", "test"))
        with patch.object(checks, "run", side_effect=failure), \
                patch.object(checks, "start", start), \
                patch.object(checks.os, "killpg") as killpg, \
                patch("sys.stdout", new_callable=io.StringIO):
            with self.assertRaises(subprocess.CalledProcessError):
                checks.go_fast_tests("core", {"core/internal/leaf/leaf.go"}, False)
        self.assertEqual(killpg.call_args.args[0], started.pid)

    def test_an_interrupt_while_waiting_for_dependents_terminates_them(self):
        self.write_go_module()
        started, start = self.fake_dependents(0)
        waits = []

        def wait():
            waits.append(1)
            if len(waits) == 1:
                raise KeyboardInterrupt
            return started.returncode

        started.wait = wait
        with patch.object(checks, "run"), patch.object(checks, "start", start), \
                patch.object(checks.os, "killpg") as killpg, \
                patch("sys.stdout", new_callable=io.StringIO):
            with self.assertRaises(KeyboardInterrupt):
                checks.go_fast_tests("core", {"core/internal/leaf/leaf.go"}, False)
        self.assertEqual(killpg.call_args.args[0], started.pid)

    # Only the files the release tooling cannot generate from VERSION itself.
    VERSION_SOURCES = {
        "VERSION": "v0.1.0\n",
        "web-ui/package.json": '{\n  "name": "web-ui",\n  "version": "0.1.0"\n}\n',
    }

    def write_release_fixture(self):
        """A repo carrying the real version tooling, so bumps verify for real."""
        for name in ("version-managed-files.sh", "read-version.sh", "sync-version.sh",
                     "set-version.sh", "ci-release-base.py"):
            source = Path(__file__).resolve().parents[1] / name
            destination = self.root / "scripts" / name
            destination.parent.mkdir(parents=True, exist_ok=True)
            destination.write_bytes(source.read_bytes())
            destination.chmod(0o755)
        for path, content in self.VERSION_SOURCES.items():
            self.write(path, content)
        self.set_version("v0.1.0")
        self.git("add", ".")
        self.git("commit", "-qm", "version tooling")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def set_version(self, version):
        subprocess.check_output(["bash", str(self.root / "scripts/set-version.sh"), version],
                                cwd=self.root, stderr=subprocess.PIPE)

    def bump_version(self, version):
        self.set_version(version)
        self.git("add", "--", *sorted(checks.version_managed_files()))
        self.git("commit", "-qm", f"Prepare release {version}")

    def test_release_version_bump_selects_no_tests(self):
        self.write_release_fixture()
        base = self.git("rev-parse", "HEAD").decode().strip()
        self.bump_version("v0.1.1")
        changed = checks.changed_paths("fast")
        # The bump is exactly the shared list the CI short-circuit reads.
        self.assertEqual(changed, checks.version_managed_files())
        with patch.object(checks, "run") as run, \
                patch("sys.stdout", new_callable=io.StringIO) as out:
            checks.fast_tests(changed, base)
        self.assertEqual(run.call_args_list, [])
        self.assertIn("release version bump only; source commit verified by CI", out.getvalue())
        # Same commits, but an uncommitted edit the commit walk cannot see.
        self.write("VERSION", "v9.9.9\n")
        self.assertFalse(checks.release_bump_only(changed, base))
        self.git("checkout", "--", "VERSION")
        # Consecutive bumps in one push are still only bumps.
        self.bump_version("v0.1.2")
        self.assertTrue(checks.release_bump_only(checks.changed_paths("fast"), base))

    def test_only_a_regenerated_bump_skips_selection(self):
        self.write_release_fixture()
        base = self.git("rev-parse", "HEAD").decode().strip()
        # A hand edit of a version-managed file is not a generated bump, even
        # though its path is on the list: package.json also carries dependencies.
        self.write("web-ui/package.json", '{\n  "name": "web-ui",\n  "version": "0.1.0",\n'
                                          '  "dependencies": {"first": "1.0.0"}\n}\n')
        self.git("add", ".")
        self.git("commit", "-qm", "add a dependency")
        changed = checks.changed_paths("fast")
        self.assertFalse(changed - checks.version_managed_files())
        self.assertFalse(checks.release_bump_only(changed, base))
        self.assertIn(("pnpm", "-C", "web-ui", "run", "test:unit"),
                      self.fast_commands(changed, base))
        # Nor is a bump that smuggles a dependency in beside the version fields,
        # even though its diff is exactly the list: regenerating the parent's
        # files at the new version does not reproduce it.
        dependencies = self.git("rev-parse", "HEAD").decode().strip()
        self.set_version("v0.1.1")
        self.write("web-ui/package.json", '{\n  "name": "web-ui",\n  "version": "0.1.1",\n'
                                          '  "dependencies": {"first": "1.0.0", "second": "2.0.0"}\n}\n')
        self.git("add", "--", *sorted(checks.version_managed_files()))
        self.git("commit", "-qm", "Prepare release v0.1.1")
        changed = checks.changed_paths("fast")
        self.assertEqual(changed, checks.version_managed_files())
        self.assertFalse(checks.release_bump_only(changed, dependencies))

    def test_a_bump_mixed_with_other_work_or_local_edits_still_runs_tests(self):
        self.write_release_fixture()
        base = self.git("rev-parse", "HEAD").decode().strip()
        self.write("core/a.go", "package core\n\nfunc A() {}\n")
        self.git("add", ".")
        self.git("commit", "-qm", "source change")
        self.bump_version("v0.1.1")
        changed = checks.changed_paths("fast")
        self.assertFalse(checks.release_bump_only(changed, base))
        self.assertIn(("go", "test", "-short", FAST_TIER_GO_TIMEOUT, "./."), self.fast_commands(changed, base))
        # A base at HEAD leaves the walk no commit to clear.
        head = self.git("rev-parse", "HEAD").decode().strip()
        self.assertFalse(checks.release_bump_only({"VERSION"}, head))

    def test_a_detector_that_cannot_answer_fails_closed(self):
        self.write_release_fixture()
        # Commit the break, so the status guard cannot stand in for the detector.
        self.write("scripts/ci-release-base.py", "import sys\n\nsys.exit(3)\n")
        self.git("add", ".")
        self.git("commit", "-qm", "break the release detector")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")
        base = self.git("rev-parse", "HEAD").decode().strip()
        self.bump_version("v0.1.1")
        changed = checks.changed_paths("fast")
        self.assertEqual(changed, checks.version_managed_files())
        self.assertFalse(checks.release_bump_only(changed, base))
        # A missing file list is just as unverifiable.
        self.git("rm", "-q", "scripts/version-managed-files.sh")
        self.git("commit", "-qm", "drop the list")
        self.assertFalse(checks.release_bump_only(changed, base))

    def write_routes(self, path, routes):
        document = {"version": 1, "route_count": len(routes),
                    "routes": [{"method": m, "path": p, "access_class": c} for m, p, c in routes]}
        self.write(path, json.dumps(document) + "\n")

    def test_route_comparison_reports_additions_removals_and_reclassification(self):
        self.write_routes(checks.ROUTE_INVENTORY, [("GET", "/a", "public"), ("GET", "/b", "public")])
        self.git("add", ".")
        self.git("commit", "-qm", "routes")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")
        self.write_routes(checks.ROUTE_INVENTORY,
                          [("GET", "/a", "private"), ("POST", "/c", "public")])
        with patch("sys.stdout", new_callable=io.StringIO) as out:
            checks.route_changes()
        report = out.getvalue()
        self.assertIn("new route POST /c", report)
        self.assertIn("removed route GET /b", report)
        self.assertIn("reclassified GET /a: public -> private", report)
        # Advisory only: a route change must never block the commit.
        self.git("checkout", "--", checks.ROUTE_INVENTORY)
        with patch("sys.stdout", new_callable=io.StringIO) as out:
            checks.route_changes()
        self.assertIn("HTTP routes unchanged", out.getvalue())

    def test_route_comparison_skips_a_missing_baseline(self):
        with patch("sys.stdout", new_callable=io.StringIO) as out:
            checks.route_changes()
        self.assertIn("Could not compare", out.getvalue())

    def push(self, content):
        return subprocess.run([str(PUSH_HOOK), "origin", "local-test-remote"], cwd=self.root,
                              input=content, text=True, capture_output=True)

    def fake_pre_commit(self):
        self.write(".venv/bin/pre-commit", "#!/usr/bin/env python3\nimport sys\nprint(sys.stdin.read(), end='')\n")
        (self.root / ".venv/bin/pre-commit").chmod(0o755)

    def test_push_deletions_skip_checks_and_head_input_is_preserved(self):
        head = self.git("rev-parse", "HEAD").decode().strip()
        deletion = f"(delete) {'0' * 40} refs/heads/old {head}\n"
        self.assertEqual(self.push(deletion).returncode, 0)
        self.fake_pre_commit()
        update = f"refs/heads/main {head} refs/heads/main {'0' * 40}\n"
        result = self.push(update + deletion)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout, update + deletion)

    def test_push_without_precommit_uses_the_focused_tier(self):
        self.write("scripts/git-hooks/checks.py", "import sys\nprint(sys.argv[1])\n")
        head = self.git("rev-parse", "HEAD").decode().strip()
        update = f"refs/heads/main {head} refs/heads/main {'0' * 40}\n"
        result = self.push(update)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.strip(), "prepush")

    def test_push_rejects_other_tree_and_accepts_annotated_tag_at_head(self):
        base = self.git("rev-parse", "HEAD").decode().strip()
        self.write("cli/second.go", "package cli\n")
        self.git("add", ".")
        self.git("commit", "-qm", "second")
        result = self.push(f"refs/heads/old {base} refs/heads/old {'0' * 40}\n")
        self.assertEqual(result.returncode, 1)
        self.assertIn("Check out refs/heads/old", result.stderr)
        self.fake_pre_commit()
        self.git("tag", "-a", "vtest", "-m", "test tag")
        tag = self.git("rev-parse", "vtest").decode().strip()
        result = self.push(f"refs/tags/vtest {tag} refs/tags/vtest {'0' * 40}\n")
        self.assertEqual(result.returncode, 0, result.stderr)

    def fake_generator(self, *argv, **kwargs):
        if "./cmd/contract-gen" in argv:
            out = Path(argv[argv.index("--out") + 1])
            for path in ("meta/commands.json", "meta/event_ref_rules.json", "meta/taxonomy.json",
                         "docs/commands.md", "go/client/client_gen.go", "ts/client.ts"):
                file = out / path
                file.parent.mkdir(parents=True, exist_ok=True)
                file.write_text("generated\n")
        elif "./cmd/route-inventory" in argv:
            Path(argv[argv.index("--out") + 1]).write_text("generated\n")

    def stage_generated(self):
        for path in ("contracts/gen/meta/commands.json", "contracts/gen/meta/event_ref_rules.json",
                     "contracts/gen/meta/taxonomy.json", "contracts/gen/meta/routes.json",
                     "contracts/gen/docs/commands.md", "contracts/gen/go/client/client_gen.go",
                     "contracts/gen/ts/client.ts", "cli/internal/registry/commands.json",
                     "cli/internal/registry/event_ref_rules.json", "cli/internal/registry/taxonomy.json",
                     "cli/docs/generated/commands.md", "web-ui/src/lib/generated/event_ref_rules.json",
                     "web-ui/src/lib/generated/taxonomy.json"):
            self.write(path, "generated\n")
        self.git("add", ".")

    def test_drift_uses_index_and_does_not_overwrite_unstaged_work(self):
        self.stage_generated()
        path = "contracts/gen/ts/client.ts"
        self.write(path, "unstaged work\n")
        with patch.object(checks, "run", side_effect=self.fake_generator):
            checks.contract_drift(staged=True)
            with self.assertRaisesRegex(RuntimeError, "client.ts"):
                checks.contract_drift()
        self.assertEqual((self.root / path).read_text(), "unstaged work\n")

    def test_drift_rejects_missing_extra_and_changed_mirrors(self):
        self.stage_generated()
        self.git("rm", "-qf", "contracts/gen/ts/client.ts")
        self.write("cli/internal/registry/obsolete.json", "old\n")
        self.write("web-ui/src/lib/generated/taxonomy.json", "stale\n")
        self.git("add", ".")
        with patch.object(checks, "run", side_effect=self.fake_generator):
            with self.assertRaises(RuntimeError) as failure:
                checks.contract_drift(staged=True)
        for name in ("client.ts", "obsolete.json", "taxonomy.json"):
            self.assertIn(name, str(failure.exception))


if __name__ == "__main__":
    unittest.main()
