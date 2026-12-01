"""Exercise the route warning against local Git snapshots."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[1] / 'check-new-routes-vs-base.py'


def route(method, path, access_class='workspace_business_surface'):
    return {'method': method, 'path': path, 'access_class': access_class}


class NewRoutesTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.repo = Path(scratch.name)
        self.env = {key: value for key, value in os.environ.items() if not key.startswith('GITHUB_')}
        self.env.update(GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull)
        self.git('init', '-b', 'main')
        self.git('config', 'user.name', 'CI Test')
        self.git('config', 'user.email', 'ci@example.invalid')
        self.inventory = self.repo / 'contracts/gen/meta/routes.json'
        self.inventory.parent.mkdir(parents=True)

    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.repo, env=self.env, text=True).strip()

    def write_routes(self, *routes):
        self.inventory.write_text(json.dumps({'version': 1, 'routes': routes}), encoding='utf-8')

    def commit(self):
        self.git('add', '.')
        self.git('commit', '--allow-empty', '-m', 'Inventory snapshot')
        return self.git('rev-parse', 'HEAD')

    def check_routes(self, **event_env):
        return subprocess.run([sys.executable, str(SCRIPT)], cwd=self.repo,
                              env={**self.env, **event_env}, capture_output=True, text=True)

    def test_new_routes_warn_and_exit_zero(self):
        self.write_routes(route('GET', '/widgets'))
        base = self.commit()
        self.git('update-ref', 'refs/remotes/origin/main', base)
        self.write_routes(route('GET', '/widgets'), route('POST', '/widgets'))
        self.commit()
        self.write_routes(route('GET', '/widgets'), route('POST', '/widgets'), route('GET', '/gadgets'))

        result = self.check_routes()

        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(result.stdout.startswith('::warning::'))
        self.assertIn('POST /widgets', result.stdout)
        self.assertIn('GET /gadgets', result.stdout)
        self.assertNotIn('GET /widgets', result.stdout)
        self.assertIn('Git-on-my-level/agent-nexus-saas', result.stdout)
        self.assertIn('workspaceProxyRoutePolicies', result.stdout)
        self.assertIn('controlplane/internal/controlplane/workspace_proxy_route_policy.go', result.stdout)
        self.assertIn('outsideInventory', result.stdout)
        self.assertIn('make oss-route-drift', result.stdout)

    def test_no_new_routes_is_silent(self):
        self.write_routes(route('GET', '/widgets'), route('GET', '/gadgets'))
        self.commit()
        for routes in [(route('GET', '/widgets'), route('GET', '/gadgets')),
                       (route('GET', '/widgets'),),
                       (route('GET', '/widgets', 'authenticated_principal_surface'), route('GET', '/gadgets'))]:
            with self.subTest(routes=routes):
                self.write_routes(*routes)
                result = self.check_routes()
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout, '')
                self.assertEqual(result.stderr, '')

    def test_malformed_inventory_fails_in_either_snapshot(self):
        self.write_routes()
        self.commit()
        for malformed in ['{', '{"version": 1, "routes": [], "route_count": NaN}',
                          '{"version": 1, "routes": [{"path": "/widgets"}]}']:
            with self.subTest(malformed=malformed):
                self.inventory.write_text(malformed, encoding='utf-8')
                result = self.check_routes()
                self.assertNotEqual(result.returncode, 0)
                self.assertIn('Could not compare route inventories', result.stderr)

        self.commit()
        self.write_routes()
        result = self.check_routes()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Could not compare route inventories', result.stderr)

    def test_missing_base_inventory_is_empty(self):
        self.commit()
        self.write_routes(route('GET', '/widgets'))
        result = self.check_routes()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('GET /widgets', result.stdout)

    def test_push_uses_before_sha_then_falls_back_to_parent(self):
        self.write_routes()
        before = self.commit()
        self.write_routes(route('GET', '/widgets'))
        self.commit()
        self.write_routes(route('GET', '/widgets'), route('GET', '/gadgets'))
        self.git('update-ref', 'refs/remotes/origin/main', self.commit())
        event = self.repo / 'event.json'
        event.write_text(json.dumps({'before': before}), encoding='utf-8')
        push = {'GITHUB_EVENT_NAME': 'push', 'GITHUB_REF': 'refs/heads/main'}

        result = self.check_routes(**push, GITHUB_EVENT_PATH=str(event))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('GET /widgets', result.stdout)
        self.assertIn('GET /gadgets', result.stdout)

        result = self.check_routes(**push)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn('GET /widgets', result.stdout)
        self.assertIn('GET /gadgets', result.stdout)

    def test_pull_request_falls_back_to_merge_base_with_target(self):
        self.write_routes()
        common = self.commit()
        self.git('branch', '-m', 'target')
        self.write_routes(route('GET', '/widgets'), route('GET', '/gadgets'))
        self.commit()
        self.git('switch', '--quiet', '-c', 'feature', common)
        self.write_routes(route('GET', '/widgets'))
        self.commit()

        result = self.check_routes(GITHUB_EVENT_NAME='pull_request', GITHUB_BASE_REF='target')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('GET /widgets', result.stdout)

    def test_pull_request_prefers_target_over_origin_main(self):
        # origin/main already has the route; the PR target does not. Comparing
        # against main would stay silent, so the warning must use the target.
        self.write_routes()
        common = self.commit()
        self.git('branch', 'target', common)
        self.write_routes(route('GET', '/widgets'))
        self.git('update-ref', 'refs/remotes/origin/main', self.commit())
        self.git('switch', '--quiet', '-c', 'feature', 'target')
        self.write_routes(route('GET', '/widgets'))
        self.commit()

        result = self.check_routes(GITHUB_EVENT_NAME='pull_request', GITHUB_BASE_REF='target')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('GET /widgets', result.stdout)
