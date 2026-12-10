import io
import pathlib
import runpy
import unittest

report = runpy.run_path(str(pathlib.Path(__file__).resolve().parents[1] / "perf" / "write-latency-report.py"))["report"]


class LatencyReportTest(unittest.TestCase):
    def test_mixed_log(self):
        records = ["other", "startup ready_ms=19", "INFO startup phase=ping ms=3",
                   "usage_scan caller=heartbeat lock_wait_ms=113 scan_ms=0",
                   "slow_write op=heartbeat wait_ms=2000 hold_ms=0 outcome=begin_error",
                   "background_loop=heartbeat runs=2 busy_ms=930 wait_ms=4 hold_ms=10 io_ms=310",
                   "token_issuance grant=assertion count=8", "bridge_checkin jobs_changed=false count=4",
                   'INFO agents request method=GET route=/agents status=200 duration_us=730000 phases_us="map[roster_runs:540000]" phase_rows=map[roster_runs:23]']
        records += [f"slow_write op=ruling wait_ms=10 hold_ms={n} outcome=commit" for n in range(301, 401)]
        out = io.StringIO()
        self.assertEqual(report(records, out, io.StringIO()), 0)
        self.assertIn("slow_write\truling\thold_ms\t100\t350.000\t399.000\t400.000", out.getvalue())
        self.assertIn("roster_runs_rows\t1\t23.000", out.getvalue())
        self.assertIn("bridge_checkin\tfalse\tcount\t4", out.getvalue())
        self.assertNotIn("slow_write\theartbeat\thold_ms", out.getvalue())

    def test_slog_text_handler_http_messages(self):
        # Go slog.TextHandler quotes multi-word message and map values.
        line = ('time=2026-01-01T00:00:00.000Z level=INFO msg="agents request" '
                'phase_rows=map[roster_runs:7] phase_counts=map[roster_runs:1] method=GET '
                'route=/agents status=200 request_id=test duration_us=700000 '
                'phases_us="map[auth_admission:300 roster_runs:690000]" canceled=false')
        for message in ("agents request", "inbox request", "resource write request"):
            with self.subTest(message=message):
                out = io.StringIO()
                self.assertEqual(report([line.replace("agents request", message)], out, io.StringIO()), 0)
                self.assertIn("request\tGET./agents\troster_runs_ms\t1\t690.000", out.getvalue())
                self.assertIn("request\tGET./agents\troster_runs_rows\t1\t7.000", out.getvalue())

    def test_lock_only_wait_does_not_add_a_scan(self):
        records = ["usage_scan caller=heartbeat lock_wait_ms=120",
                   "usage_scan caller=heartbeat lock_wait_ms=0 scan_ms=350"]
        out = io.StringIO()
        self.assertEqual(report(records, out, io.StringIO()), 0)
        self.assertIn("lock_wait_ms\t2\t0.000\t120.000\t120.000", out.getvalue())
        self.assertIn("scan_ms\t1\t350.000\t350.000\t350.000", out.getvalue())

    def test_invalid_record(self):
        self.assertEqual(report(["slow_write op=test wait_ms=oops"], io.StringIO(), io.StringIO()), 1)


if __name__ == "__main__":
    unittest.main()
