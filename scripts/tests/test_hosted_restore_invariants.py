"""Regression tests for hosted restore SQLite sidecar cleanup and checksum verification."""

import hashlib
import subprocess
import tempfile
import unittest
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
COMMON_SH = REPO / "scripts/hosted/common.sh"


def sha256_hex(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def run_common(snippet: str) -> subprocess.CompletedProcess:
    return subprocess.run(
        ["bash", "-euo", "pipefail", "-c", f'source "{COMMON_SH}"\n{snippet}'],
        cwd=REPO,
        capture_output=True,
        text=True,
    )


class HostedRestoreInvariantsTest(unittest.TestCase):
    def test_verify_backup_checksums_rejects_empty_and_path_traversal(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            outside = root / "outside.txt"
            outside.write_text("secret\n")
            bundle = root / "bundle"
            bundle.mkdir()
            data = bundle / "data.txt"
            data.write_text("hello\n")

            # Empty SHA256SUMS must fail.
            (bundle / "SHA256SUMS").write_text("\n")
            res = run_common(f'verify_backup_checksums "{bundle}"')
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("no entries", res.stderr)

            # Traversal path must fail even when checksum matches outside file.
            (bundle / "SHA256SUMS").write_text(f"{sha256_hex(outside)}  ../outside.txt\n")
            res = run_common(f'verify_backup_checksums "{bundle}"')
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("unsafe checksum path", res.stderr)

            # Absolute path must fail.
            (bundle / "SHA256SUMS").write_text(f"{sha256_hex(outside)}  /etc/hosts\n")
            res = run_common(f'verify_backup_checksums "{bundle}"')
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("unsafe checksum path", res.stderr)

            # Uppercase hex hash matching regex must pass after case normalization.
            (bundle / "SHA256SUMS").write_text(f"{sha256_hex(data).upper()}  data.txt\n")
            res = run_common(f'verify_backup_checksums "{bundle}"')
            self.assertEqual(res.returncode, 0, msg=res.stderr)

    def test_upsert_env_var_same_dir_atomic_and_cleans_temp_files(self):
        with tempfile.TemporaryDirectory() as tmp:
            env_file = Path(tmp) / "env.production"
            env_file.write_text("A='1'\nB='old'\n")
            res = run_common(f'upsert_env_var "{env_file}" B "new\'val"\nupsert_env_var "{env_file}" C "added"')
            self.assertEqual(res.returncode, 0, msg=res.stderr)
            self.assertEqual(sorted(p.name for p in Path(tmp).iterdir()), ["env.production"])
            decoded = run_common(f'dotenv_get "{env_file}" B && dotenv_get "{env_file}" C')
            self.assertEqual(decoded.returncode, 0, msg=decoded.stderr)
            self.assertEqual(decoded.stdout.splitlines(), ["new'val", "added"])


if __name__ == "__main__":
    unittest.main()
