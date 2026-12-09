"""Pins the installed pre-push entry and the focused tier's missing-base fallback."""

import importlib.util
import io
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch


HERE = Path(__file__).resolve().parent
REPO = HERE.parents[1]
spec = importlib.util.spec_from_file_location("checks", HERE / "checks.py")
checks = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checks)


def local_hooks(text):
    """{hook id: {key: value}} for the flat `repo: local` hooks, without PyYAML."""
    hooks, current = {}, None
    for raw in text.splitlines():
        line = raw.split(" #", 1)[0].rstrip()
        stripped = line.strip()
        if stripped.startswith("- id:"):
            current = hooks.setdefault(stripped.split(":", 1)[1].strip(), {})
        elif current is not None and ":" in stripped and not stripped.startswith(("-", "#")):
            key, value = stripped.split(":", 1)
            current[key.strip()] = value.strip()
    return hooks


def make_recipe(text, target):
    """The recipe lines of a Makefile target."""
    lines = text.splitlines()
    start = next(i for i, line in enumerate(lines) if line.startswith(target + ":"))
    recipe = []
    for line in lines[start + 1:]:
        if not line.startswith("\t"):
            break
        recipe.append(line.strip())
    return recipe


class PrePushEntryTest(unittest.TestCase):
    """A later edit must not silently point the push hook back at the wider suite (#606)."""

    def test_push_hook_runs_the_focused_tier(self):
        config = (REPO / ".pre-commit-config.yaml").read_text()
        self.assertRegex(config, r"(?m)^default_install_hook_types: \[.*\bpre-push\b.*\]$")
        hook = local_hooks(config).get("test-prepush")
        self.assertIsNotNone(hook, "the test-prepush hook is missing")
        self.assertEqual(hook.get("entry"), "make test-prepush")
        self.assertEqual(hook.get("stages"), "[pre-push]")
        self.assertEqual(hook.get("pass_filenames"), "false")
        pushing = [name for name, h in local_hooks(config).items()
                   if "pre-push" in h.get("stages", "")]
        self.assertEqual(pushing, ["test-prepush"])

    def test_make_target_runs_the_prepush_tier(self):
        recipe = make_recipe((REPO / "Makefile").read_text(), "test-prepush")
        self.assertEqual(recipe, ["$(PYTHON) -B scripts/git-hooks/checks.py prepush"])

    def test_parser_sees_a_regressed_entry(self):
        regressed = "  - id: test-prepush\n    entry: make test-fast\n    stages: [pre-push]\n"
        self.assertEqual(local_hooks(regressed)["test-prepush"]["entry"], "make test-fast")


class MissingBaseTest(unittest.TestCase):
    """Without origin/main the focused tier would defer every Go module (#607)."""

    def setUp(self):
        clean = {k: v for k, v in os.environ.items() if not k.startswith(("GIT_", "ANX_"))}
        clean.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull)
        env_patch = patch.dict(os.environ, clean, clear=True)
        env_patch.start()
        self.addCleanup(env_patch.stop)
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        root_patch = patch.object(checks, "ROOT", self.root)
        root_patch.start()
        self.addCleanup(root_patch.stop)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "Hook tests")
        self.git("config", "user.email", "hooks@example.test")
        self.git("config", "commit.gpgsign", "false")
        self.git("config", "core.hooksPath", os.devnull)
        self.write("Makefile", "all:\n")
        for module in checks.GO_MODULES:
            self.write(f"{module}/go.mod", f"module example.test/{module}\n\ngo 1.22\n")
            self.write(f"{module}/a.go", f"package {module}\n")
        self.git("add", ".")
        self.git("commit", "-qm", "base")

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.root, stderr=subprocess.PIPE)

    def write(self, path, content):
        file = self.root / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(content)

    def main(self, *argv):
        with patch.object(sys, "argv", ["checks.py", *argv]), \
                patch.object(sys, "stdout", new_callable=io.StringIO) as output:
            checks.main()
        return output.getvalue()

    def test_missing_base_turns_the_focused_tier_into_the_wide_run(self):
        with patch.object(checks, "fast_tests") as fast:
            output = self.main("prepush")
        self.assertIsNone(fast.call_args.args[1])
        self.assertFalse(fast.call_args.kwargs["prepush"])
        self.assertIn("no merge base", output)

    def test_missing_base_runs_every_go_module_whole(self):
        with patch.object(checks, "go_fast_tests") as go, \
                patch.object(checks, "ui_fast_tests"), \
                patch.object(checks, "run"):
            output = self.main("prepush")
        ran = {call.args[0]: call.args[2] for call in go.call_args_list}
        self.assertEqual(ran, {module: True for module in checks.GO_MODULES})
        self.assertNotIn("deferred", output)

    def test_a_resolvable_base_keeps_the_focused_tier(self):
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")
        self.write("cli/go.mod", "module example.test/cli\n\ngo 1.23\n")
        with patch.object(checks, "go_fast_tests") as go, patch.object(checks, "run") as run:
            output = self.main("prepush")
        go.assert_not_called()
        run.assert_not_called()
        self.assertIn("cli: broad Go checks deferred", output)
        self.assertNotIn("no merge base", output)

    def test_an_explicit_base_that_cannot_resolve_still_fails(self):
        with patch.object(checks, "fast_tests") as fast, \
                self.assertRaises(subprocess.CalledProcessError):
            self.main("prepush", "--base", "nonexistent")
        fast.assert_not_called()


if __name__ == "__main__":
    unittest.main()
