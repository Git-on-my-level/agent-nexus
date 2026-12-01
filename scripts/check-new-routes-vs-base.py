#!/usr/bin/env python3
"""Warn when the working tree adds routes that need hosted proxy policy."""

import json
import os
from pathlib import Path
import subprocess
import sys


INVENTORY = 'contracts/gen/meta/routes.json'


def git(*args, check=True):
    return subprocess.run(['git', *args], check=check, capture_output=True).stdout


def resolve_commit(ref):
    return git('rev-parse', '--verify', '--quiet', '--end-of-options',
               f'{ref}^{{commit}}', check=False).decode().strip()


def base_commit():
    event = os.environ.get('GITHUB_EVENT_NAME')
    if event == 'push' and os.environ.get('GITHUB_REF') == 'refs/heads/main':
        event_path = os.environ.get('GITHUB_EVENT_PATH')
        before = json.loads(Path(event_path).read_bytes()).get('before') if event_path else None
        # An all-zero before SHA represents a newly created ref.
        if before and before.strip('0'):
            base = resolve_commit(before)
            if base:
                return base
        return resolve_commit('HEAD^')

    # Prefer the PR/merge-group target, even when origin/main is also present.
    base_ref = os.environ.get('GITHUB_BASE_REF')
    if event in {'pull_request', 'merge_group'} and base_ref:
        for prefix in ('refs/remotes/origin/', 'refs/heads/', ''):
            base = resolve_commit(prefix + base_ref)
            if base:
                merge_base = git('merge-base', 'HEAD', base, check=False).decode().strip()
                return merge_base or base

    for ref in ('refs/remotes/origin/main', 'refs/heads/main'):
        base = resolve_commit(ref)
        if base:
            return base

    raise ValueError('could not resolve the base branch for the route inventory comparison')


def reject_json_constant(value):
    raise ValueError(f'invalid JSON constant {value}')


def read_routes(contents, source):
    try:
        inventory = json.loads(contents, parse_constant=reject_json_constant)
    except ValueError as error:
        raise ValueError(f'{source}: {error}') from error

    if (not isinstance(inventory, dict) or type(inventory.get('version')) is not int
            or inventory['version'] != 1 or not isinstance(inventory.get('routes'), list)):
        raise ValueError(f'{source}: expected a version 1 route inventory')

    routes = set()
    for index, route in enumerate(inventory['routes']):
        if not isinstance(route, dict) or not all(
            isinstance(route.get(key), str) and route[key].strip()
            for key in ('method', 'path', 'access_class')
        ):
            raise ValueError(f'{source}: invalid route at index {index}')
        routes.add((route['method'], route['path']))
    return routes


def main():
    try:
        head_routes = read_routes(Path(INVENTORY).read_bytes(), INVENTORY)
        base = base_commit()
        base_routes = set()
        if base and git('ls-tree', base, '--', INVENTORY):
            source = f'{base}:{INVENTORY}'
            base_routes = read_routes(git('show', source), source)
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        print(f'Could not compare route inventories: {error}', file=sys.stderr)
        return 1

    new_routes = sorted(head_routes - base_routes)
    if new_routes:
        routes = '\n'.join(f'  {method} {path}' for method, path in new_routes)
        message = (
            f'New OSS HTTP routes require hosted proxy policy.\n{routes}\n'
            'In the private Git-on-my-level/agent-nexus-saas repo, add rows to '
            'workspaceProxyRoutePolicies in controlplane/internal/controlplane/'
            'workspace_proxy_route_policy.go. Set outsideInventory to this OSS PR '
            'while the SaaS submodule pin lacks the routes. Run make oss-route-drift '
            'in the SaaS repo.'
        )
        # Escape annotation data so route text stays inside one workflow command.
        escaped = message.replace('%', '%25').replace('\r', '%0D').replace('\n', '%0A')
        print(f'::warning::{escaped}')
    return 0


if __name__ == '__main__':
    sys.exit(main())
