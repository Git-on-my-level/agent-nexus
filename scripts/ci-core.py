#!/usr/bin/env python3
"""Discover core tests and run a disjoint, exhaustive CI partition.

Hash top-level names, including examples/fuzz seeds, so new tests cannot escape
CI. go test still runs every subtest. No Go test source or local targets change.
"""
import argparse
import hashlib
import json
import re
import subprocess
import sys


# Explicit measured fixtures only. New tests default to the correctness gate,
# even when their names mention performance or latency.
MEASURED = (
    'TestPerformanceRoutes',
    'TestPerformancePMPresence',
    'TestPerformanceColdStartReads',
    'TestPerformanceWorkSummaryBudgetAndPlans',
    'TestPerformanceInboxAskStalenessBudgetAndPlans',
    'TestResourceAccessCommonReadPerformance',
    'TestResourceAccessLargeDenialPrepareAndPMRoutes',
    'TestPerformanceStartupAndMigrations',
    'TestOverviewSmallWorkspaceLatency',
    'TestOverviewPersonalSizedWorkspaceLatency',
    'TestOverviewDenseAccessWorkspaceLatency',
    'TestEventsStreamPublicProbeLatencyDoesNotWaitForHiddenPollTicks',
    # Migration 150 scale fixtures: a 100k-edge WAL-bound measurement and a
    # 20k-edge reclamation measurement. Both are measured, not correctness
    # gates, and the storage package is already near the blocking-lane budget.
    'TestMigration150DenseFixtureWALBound',
    'TestMeasureLegacyAccessLedgerReduction',
)
ADVISORY = '^(' + '|'.join(MEASURED) + ')$'
# The advisory lane discovers by name; keep the measured fixtures that do not
# carry a Performance/Latency suffix in its explicit run set.
ADVISORY_RUN = ('^Test.*(Performance|Latency)'
                '|^TestResourceAccess(CommonReadPerformance|LargeDenialPrepareAndPMRoutes)$'
                '|^TestMigration150DenseFixtureWALBound$'
                '|^TestMeasureLegacyAccessLedgerReduction$')


def other_packages(packages):
    return [p for p in packages if not p.endswith('/internal/server')
            and not re.search(r'/internal/primitives(/|$)', p)]


def shard_names(names, index, count):
    return sorted(name for name in names
                  if int.from_bytes(hashlib.sha256(name.encode()).digest()[:8], 'big') % count == index - 1)


def discover(package):
    command = ['go', 'test', '-list', '.', package]
    for attempt in range(2):
        try:
            result = subprocess.run(command, check=True, capture_output=True, text=True)
            break
        except subprocess.CalledProcessError as error:
            print(f'Test discovery for {package} failed (attempt {attempt + 1}/2, '
                  f'exit {error.returncode}).', file=sys.stderr, flush=True)
            for name, output in [('stdout', error.stdout), ('stderr', error.stderr)]:
                if output:
                    print(f'{name}:\n{output}', file=sys.stderr, flush=True)
            if attempt == 1:
                raise
            print('Retrying test discovery once.', file=sys.stderr, flush=True)
    return sorted(set(line for line in result.stdout.splitlines()
                      if re.fullmatch(r'(Test|Example|Fuzz)\w*', line)))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('partition', choices=['server', 'primitives', 'other', 'advisory'])
    parser.add_argument('--shard', type=int, default=1)
    parser.add_argument('--count', type=int, default=3)
    parser.add_argument('--plan', action='store_true')
    args = parser.parse_args()
    if not 1 <= args.shard <= args.count:
        parser.error('shard must be within count')
    if args.partition == 'server':
        names = [name for name in discover('./internal/server') if not re.search(ADVISORY, name)]
        if not names:
            raise RuntimeError('server discovery returned no tests')
        plan = [shard_names(names, index, args.count) for index in range(1, args.count + 1)]
        if any(not shard for shard in plan):
            raise RuntimeError('empty server shard')
        print(json.dumps({'counts': [len(shard) for shard in plan], 'names': plan}, indent=2), flush=True)
        command = ['go', 'test', '-parallel=2', '-timeout=25m', './internal/server',
                   '-run', '^(' + '|'.join(plan[args.shard - 1]) + ')$']
    elif args.partition == 'advisory':
        # Route scale fixtures retain their dedicated measured/sharded lane.
        command = ['go', 'test', '-parallel=2', '-timeout=25m', './...',
                   '-run', ADVISORY_RUN,
                   '-skip', '^TestPerformanceRoutes$']
    elif args.partition == 'primitives':
        command = ['go', 'test', '-parallel=2', '-timeout=25m', './internal/primitives/...', '-skip', ADVISORY]
    else:
        packages = subprocess.check_output(['go', 'list', './...'], text=True).splitlines()
        packages = other_packages(packages)
        # The storage package already takes ~21m on a slow runner on main
        # (run 44331725824). Migrations 150 and 156 added bounded upgrade cost;
        # after 156, main CI timed out at 1800.03s on 3eda5c49 and 7f2f5214
        # while remaining storage tests were still running. Keep the blocking
        # lane at 45m so runner variance does not fail a correct change; the
        # measured fixtures above stay in the advisory lane.
        command = ['go', 'test', '-parallel=2', '-timeout=45m', *packages, '-skip', ADVISORY]
    print(' '.join(command), flush=True)
    if not args.plan:
        subprocess.run(command, check=True)


if __name__ == '__main__':
    main()
