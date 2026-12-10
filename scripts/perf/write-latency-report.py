#!/usr/bin/env python3
"""Summarize core logs from stdin. Durations are milliseconds, nearest-rank percentiles.

slow_write and usage_scan are thresholded. HTTP phases are slow/error-biased
samples. Their distributions describe emitted records, not the entire workload.
Background phases are totals per five-minute reporting period.
"""
import collections
import math
import re
import shlex
import sys

HTTP_MESSAGE = r"(?:agents|inbox|resource write) request"
MARKER = re.compile(
    rf'(?:^|\s)(?:msg="(?P<message>{HTTP_MESSAGE})"(?=\s|$)|'
    rf'(?P<kind>background_loop=|(?:slow_write|usage_scan|startup|token_issuance|bridge_checkin|{HTTP_MESSAGE})(?=\s|$)))'
)


def parse_map(raw):
    if not raw.startswith("map[") or not raw.endswith("]"):
        raise ValueError("invalid phase map")
    for pair in raw[4:-1].split():
        name, value = pair.rsplit(":", 1)
        yield name, int(value)


def report(lines, out, errors):
    samples = collections.defaultdict(list)
    totals = collections.Counter()
    malformed = 0
    for number, line in enumerate(lines, 1):
        match = MARKER.search(line)
        if not match:
            continue
        kind = match["message"] or match["kind"]
        try:
            fields = dict(word.split("=", 1) for word in shlex.split(line[match.start():]) if "=" in word)
            if kind == "slow_write":
                op = fields["op"]
                totals[("slow_write", op, fields["outcome"])] += 1
                samples[("slow_write", op, "wait_ms")].append(int(fields["wait_ms"]))
                if fields["outcome"] != "begin_error":
                    samples[("slow_write", op, "hold_ms")].append(int(fields["hold_ms"]))
            elif kind == "usage_scan":
                caller = fields["caller"]
                samples[(kind, caller, "lock_wait_ms")].append(int(fields["lock_wait_ms"]))
                if "scan_ms" in fields:
                    samples[(kind, caller, "scan_ms")].append(int(fields["scan_ms"]))
            elif kind == "startup":
                if "ready_ms" in fields:
                    samples[(kind, "ready", "ms")].append(int(fields["ready_ms"]))
                else:
                    samples[(kind, fields["phase"], "ms")].append(int(fields["ms"]))
            elif kind == "background_loop=":
                name = fields["background_loop"]
                totals[("loop", name, "runs")] += int(fields["runs"])
                for metric in ("busy_ms", "wait_ms", "hold_ms", "io_ms"):
                    if metric in fields:
                        samples[("loop_interval", name, metric)].append(int(fields[metric]))
            elif kind in ("token_issuance", "bridge_checkin"):
                label = fields["grant" if kind == "token_issuance" else "jobs_changed"]
                totals[(kind, label, "count")] += int(fields["count"])
            else:
                op = fields["method"] + "." + fields["route"]
                totals[("request", op, fields["status"])] += 1
                samples[("request", op, "total_ms")].append(int(fields["duration_us"]) / 1000)
                for name, us in parse_map(fields["phases_us"]):
                    samples[("request", op, name + "_ms")].append(us / 1000)
                for name, rows in parse_map(fields.get("phase_rows", "map[]")):
                    samples[("request", op, name + "_rows")].append(rows)
        except (KeyError, ValueError):
            print(f"Malformed {kind} record on line {number}", file=errors)
            malformed += 1
    print("source\toperation\tmetric\tsamples\tp50\tp99\tmax", file=out)
    for key, values in sorted(samples.items()):
        values.sort()
        n = len(values)
        print(*key, n, *(f"{v:.3f}" for v in (values[(n-1)//2], values[math.ceil(n*.99)-1], values[-1])), sep="\t", file=out)
    print("source\toperation\tcounter\ttotal", file=out)
    for key, total in sorted(totals.items()):
        print(*key, total, sep="\t", file=out)
    return int(malformed != 0)


if __name__ == "__main__":
    sys.exit(report(sys.stdin, sys.stdout, sys.stderr))
