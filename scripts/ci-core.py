#!/usr/bin/env python3
"""Discover Core or CLI tests and run a disjoint, exhaustive CI partition.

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
    'TestPerformanceColdStartReads',
    'TestPerformanceWorkSummaryBudgetAndPlans',
    'TestPerformanceInboxAskStalenessBudgetAndPlans',
    'TestResourceAccessCommonReadPerformance',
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
                '|^TestResourceAccessCommonReadPerformance$'
                '|^TestMigration150DenseFixtureWALBound$'
                '|^TestMeasureLegacyAccessLedgerReduction$')


def other_packages(packages):
    return [p for p in packages if not p.endswith('/internal/server')
            and not p.endswith('/internal/storage')
            and not re.search(r'/internal/primitives(/|$)', p)]


def shard_names(names, index, count):
    return sorted(name for name in names
                  if int.from_bytes(hashlib.sha256(name.encode()).digest()[:8], 'big') % count == index - 1)


def discover(package, *flags):
    command = ['go', 'test', *flags, '-list', '.', package]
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
    parser.add_argument('partition', choices=['cli', 'server', 'primitives', 'storage', 'other', 'advisory'])
    parser.add_argument('--shard', type=int, default=1)
    parser.add_argument('--count', type=int, default=3)
    parser.add_argument('--plan', action='store_true')
    args = parser.parse_args()
    if not 1 <= args.shard <= args.count:
        parser.error('shard must be within count')
    if args.partition == 'cli':
        package = './integration/...'
        names = discover(package, '-tags=integration')
        shard = shard_names(names, args.shard, args.count)
        if not shard:
            raise RuntimeError('empty CLI integration shard')
        print(f'CLI integration shard {args.shard}/{args.count}: {len(shard)} of {len(names)} names', flush=True)
        command = ['go', 'test', '-v', '-timeout=12m', '-tags=integration', package,
                   '-run', '^(' + '|'.join(shard) + ')$']
    elif args.partition == 'server':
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
        # One package, so -p cannot overlap it with other work. Hash shards
        # the same way as server and storage. CI keeps GOMAXPROCS=2 per shard;
        # raising it made this package slower.
        names = [name for name in discover('./internal/primitives') if not re.search(ADVISORY, name)]
        if not names:
            raise RuntimeError('primitives discovery returned no tests')
        plan = [shard_names(names, index, args.count) for index in range(1, args.count + 1)]
        if any(not shard for shard in plan):
            raise RuntimeError('empty primitives shard')
        print(json.dumps({'counts': [len(shard) for shard in plan], 'names': plan}, indent=2), flush=True)
        command = ['go', 'test', '-parallel=2', '-timeout=20m', './internal/primitives',
                   '-run', '^(' + '|'.join(plan[args.shard - 1]) + ')$', '-skip', ADVISORY]
    elif args.partition == 'storage':
        # Storage is its own package, so the other lane's -p flag cannot overlap
        # it with anything else. Hash the same way as server: new tests cannot
        # fall out of CI, and three shards run at once.
        names = [name for name in discover('./internal/storage') if not re.search(ADVISORY, name)]
        if not names:
            raise RuntimeError('storage discovery returned no tests')
        plan = [shard_names(names, index, args.count) for index in range(1, args.count + 1)]
        if any(not shard for shard in plan):
            raise RuntimeError('empty storage shard')
        print(json.dumps({'counts': [len(shard) for shard in plan], 'names': plan}, indent=2), flush=True)
        command = ['go', 'test', '-parallel=2', '-timeout=20m', './internal/storage',
                   '-run', '^(' + '|'.join(plan[args.shard - 1]) + ')$', '-skip', ADVISORY]
    else:
        packages = subprocess.check_output(['go', 'list', './...'], text=True).splitlines()
        packages = other_packages(packages)
        # Storage is sharded on its own. The next longest packages in this lane
        # (delivery, series, auth) finish within a few minutes on main; 20m
        # leaves room for a slow runner without hiding a hang.
        command = ['go', 'test', '-parallel=2', '-timeout=20m', *packages, '-skip', ADVISORY]
    print(' '.join(command), flush=True)
    if not args.plan:
        subprocess.run(command, check=True)


if __name__ == '__main__':
    main()
