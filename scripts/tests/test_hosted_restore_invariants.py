"""Regression tests for hosted restore SQLite sidecar cleanup and checksum verification."""

import hashlib
import sqlite3
import subprocess
import tempfile
import unittest
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
COMMON_SH = REPO / "scripts/hosted/common.sh"
RESTORE_SH = REPO / "scripts/hosted/restore-workspace.sh"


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
    def test_force_restore_removes_stale_wal_shm_and_journal_sidecars(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            backup = root / "backup"
            (backup / "workspace" / "blob-store").mkdir(parents=True)
            backup_db = backup / "workspace" / "state.sqlite"

            conn = sqlite3.connect(backup_db)
            conn.execute("PRAGMA journal_mode=WAL;")
            conn.execute("CREATE TABLE items (id INTEGER PRIMARY KEY, val TEXT NOT NULL);")
            conn.execute("INSERT INTO items (id, val) VALUES (1, 'from-backup');")
            conn.commit()
            conn.execute("PRAGMA wal_checkpoint(TRUNCATE);")
            conn.close()

            manifest = backup / "manifest.env"
            manifest.write_text(
                "\n".join(
                    [
                        "FORMAT_VERSION='hosted-ops-backup/v1'",
                        "INSTANCE_NAME='src'",
                        f"SOURCE_INSTANCE_ROOT='{root / 'src'}'",
                        f"SOURCE_WORKSPACE_ROOT='{root / 'src' / 'workspace'}'",
                        "PUBLIC_ORIGIN='https://src.example.test'",
                        "BOOTSTRAP_STATE='consumed'",
                        "CONFIG_INCLUDED='false'",
                        "BLOB_BACKEND='filesystem'",
                        "BLOB_STORAGE_MODE='local'",
                        "BLOB_BACKUP_MODE='copy'",
                        "BLOB_BUNDLE_PATH='workspace/blob-store'",
                        "",
                    ]
                )
            )
            checksums = backup / "SHA256SUMS"
            checksums.write_text(
                f"{sha256_hex(backup_db)}  workspace/state.sqlite\n"
                f"{sha256_hex(manifest)}  manifest.env\n"
            )

            # Seed target with a pre-existing WAL-mode DB and live divergent WAL/SHM/journal files.
            target = root / "target"
            target_ws = target / "workspace"
            target_ws.mkdir(parents=True)
            target_db = target_ws / "state.sqlite"
            tconn = sqlite3.connect(target_db)
            tconn.execute("PRAGMA journal_mode=WAL;")
            tconn.execute("PRAGMA wal_autocheckpoint=0;")
            tconn.execute("CREATE TABLE items (id INTEGER PRIMARY KEY, val TEXT NOT NULL);")
            tconn.execute("INSERT INTO items (id, val) VALUES (1, 'stale-target');")
            tconn.execute("INSERT INTO items (id, val) VALUES (2, 'uncheckpointed-wal-row');")
            tconn.commit()
            # Keep a reader/WAL sidecar materialized on disk, then copy sidecars so they persist after close.
            wal_bytes = Path(str(target_db) + "-wal").read_bytes()
            shm_bytes = Path(str(target_db) + "-shm").read_bytes()
            tconn.close()
            Path(str(target_db) + "-wal").write_bytes(wal_bytes)
            Path(str(target_db) + "-shm").write_bytes(shm_bytes)
            Path(str(target_db) + "-journal").write_bytes(b"stale-journal")

            result = subprocess.run(
                [
                    "bash",
                    str(RESTORE_SH),
                    "--backup-dir",
                    str(backup),
                    "--target-instance-root",
                    str(target),
                    "--instance",
                    "restored",
                    "--public-origin",
                    "https://restored.example.test",
                    "--listen-port",
                    "18100",
                    "--web-ui-port",
                    "13100",
                    "--bootstrap-token-mode",
                    "clear",
                    "--force",
                ],
                cwd=REPO,
                capture_output=True,
                text=True,
            )
            self.assertEqual(result.returncode, 0, msg=result.stdout + result.stderr)
            self.assertFalse(Path(str(target_db) + "-wal").exists())
            self.assertFalse(Path(str(target_db) + "-shm").exists())
            self.assertFalse(Path(str(target_db) + "-journal").exists())

            check = sqlite3.connect(target_db)
            integrity = check.execute("PRAGMA integrity_check;").fetchone()[0]
            rows = check.execute("SELECT id, val FROM items ORDER BY id;").fetchall()
            check.close()
            self.assertEqual(integrity, "ok")
            self.assertEqual(rows, [(1, "from-backup")])

    def test_force_restore_refuses_when_target_sqlite_is_open(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            backup = root / "backup"
            (backup / "workspace" / "blob-store").mkdir(parents=True)
            backup_db = backup / "workspace" / "state.sqlite"

            conn = sqlite3.connect(backup_db)
            conn.execute("PRAGMA journal_mode=WAL;")
            conn.execute("CREATE TABLE items (id INTEGER PRIMARY KEY, val TEXT NOT NULL);")
            conn.execute("INSERT INTO items (id, val) VALUES (1, 'from-backup');")
            conn.commit()
            conn.execute("PRAGMA wal_checkpoint(TRUNCATE);")
            conn.close()

            manifest = backup / "manifest.env"
            manifest.write_text(
                "\n".join(
                    [
                        "FORMAT_VERSION='hosted-ops-backup/v1'",
                        "INSTANCE_NAME='src'",
                        f"SOURCE_INSTANCE_ROOT='{root / 'src'}'",
                        f"SOURCE_WORKSPACE_ROOT='{root / 'src' / 'workspace'}'",
                        "PUBLIC_ORIGIN='https://src.example.test'",
                        "BOOTSTRAP_STATE='consumed'",
                        "CONFIG_INCLUDED='false'",
                        "BLOB_BACKEND='filesystem'",
                        "BLOB_STORAGE_MODE='local'",
                        "BLOB_BACKUP_MODE='copy'",
                        "BLOB_BUNDLE_PATH='workspace/blob-store'",
                        "",
                    ]
                )
            )
            checksums = backup / "SHA256SUMS"
            checksums.write_text(
                f"{sha256_hex(backup_db)}  workspace/state.sqlite\n"
                f"{sha256_hex(manifest)}  manifest.env\n"
            )

            target = root / "target"
            target_ws = target / "workspace"
            target_ws.mkdir(parents=True)
            target_db = target_ws / "state.sqlite"
            live = sqlite3.connect(target_db)
            try:
                live.execute("PRAGMA journal_mode=WAL;")
                live.execute("PRAGMA wal_autocheckpoint=0;")
                live.execute("CREATE TABLE items (id INTEGER PRIMARY KEY, val TEXT NOT NULL);")
                live.execute("INSERT INTO items (id, val) VALUES (1, 'live-active');")
                live.commit()
                self.assertTrue(Path(str(target_db) + "-wal").exists())

                result = subprocess.run(
                    [
                        "bash",
                        str(RESTORE_SH),
                        "--backup-dir",
                        str(backup),
                        "--target-instance-root",
                        str(target),
                        "--instance",
                        "restored",
                        "--public-origin",
                        "https://restored.example.test",
                        "--listen-port",
                        "18100",
                        "--web-ui-port",
                        "13100",
                        "--bootstrap-token-mode",
                        "clear",
                        "--force",
                    ],
                    cwd=REPO,
                    capture_output=True,
                    text=True,
                )
                self.assertNotEqual(result.returncode, 0, msg="expected refusal while target DB is open")
                self.assertIn("stop anx-core", result.stderr)
                self.assertTrue(Path(str(target_db) + "-wal").exists(), "WAL sidecar must not be unlinked on refusal")
                rows = live.execute("SELECT id, val FROM items ORDER BY id;").fetchall()
                self.assertEqual(rows, [(1, "live-active")])
            finally:
                live.close()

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
