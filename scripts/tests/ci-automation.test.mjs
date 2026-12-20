import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join, resolve } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { balance, discoveredFiles, fileFilter } from "../ci-e2e.mjs";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const ci = readFileSync(join(root, ".github/workflows/ci.yml"), "utf8");
const gate = ci
  .slice(ci.indexOf("\n  ci-ok:") + 1)
  .split(/\n(?=  [\w-]+:\n)/)[0];
const jobs = [
  ...ci.slice(ci.indexOf("\njobs:")).matchAll(/^  ([\w-]+):$/gm),
].map((match) => match[1]);
const needs = [...gate.matchAll(/^      - ([\w-]+)$/gm)].map(
  (match) => match[1],
);

test("changes to the shared channels fixture select Core CI", () => {
  const coreFilter = ci.match(/^ {12}core:\n((?: {14}[^\n]+\n)+)/m);
  assert.ok(coreFilter);
  assert.match(coreFilter[1], /^ {14}- 'tests\/channels\/\*\*'$/m);
});

test("concurrency cancels repeated PRs while preserving every non-PR run", () => {
  const groupsAcrossWorkflows = [];
  for (const file of ["ci.yml", "system-smokes.yml", "performance.yml"]) {
    const workflow = readFileSync(
      join(root, ".github/workflows", file),
      "utf8",
    );
    const block = workflow.match(/^concurrency:\n((?:  .+\n)+)/m)[1];
    const group = block.match(/^  group: (.+)$/m)[1];
    const cancel = block.match(/^  cancel-in-progress: (.+)$/m)[1];
    // These checked-in expressions use the JS-compatible subset of GitHub's
    // expression syntax. Evaluate the real group, rather than a copied policy.
    const evaluate = (template, github) =>
      template.replace(/\$\{\{(.*?)\}\}/g, (_, expression) =>
        String(new Function("github", `return (${expression});`)(github)),
      );
    const context = (event, run, pr = 7) => ({
      workflow: file,
      event_name: event,
      run_id: run,
      ref: "refs/heads/main",
      event: event === "pull_request" ? { pull_request: { number: pr } } : {},
    });
    assert.equal(
      evaluate(group, context("pull_request", 100)),
      evaluate(group, context("pull_request", 101)),
    );
    assert.notEqual(
      evaluate(group, context("pull_request", 100)),
      evaluate(group, context("pull_request", 101, 8)),
    );
    assert.equal(evaluate(cancel, context("pull_request", 100)), "true");
    for (const event of [
      "push",
      "merge_group",
      "workflow_dispatch",
      "schedule",
    ]) {
      const runGroups = [100, 101, 102].map((run) =>
        evaluate(group, context(event, run)),
      );
      assert.equal(new Set(runGroups).size, 3, `${file}: ${event} A/B/C`);
      assert.equal(evaluate(cancel, context(event, 100)), "false");
    }
    groupsAcrossWorkflows.push(evaluate(group, context("push", 100)));
  }
  assert.equal(new Set(groupsAcrossWorkflows).size, 3);
});

test("ci-ok depends on every other job and runs even after failures", () => {
  assert.deepEqual(
    [...needs].sort(),
    jobs.filter((job) => job !== "ci-ok").sort(),
  );
  assert.match(gate, /if: always\(\)/);
  assert.match(ci, /merge_group:\s+types: \[checks_requested\]/);
  const smokes = readFileSync(
    join(root, ".github/workflows/system-smokes.yml"),
    "utf8",
  );
  assert.match(smokes, /merge_group:\s+types: \[checks_requested\]/);
});

test("the actual aggregate shell gate accepts path skips and rejects failure or cancellation in any job", () => {
  const script = gate
    .split("        run: |\n")[1]
    .split("\n")
    .map((line) => line.slice(10))
    .join("\n");
  function check(results) {
    const result = spawnSync("bash", ["-eo", "pipefail", "-c", script], {
      env: { ...process.env, NEEDS_JSON: JSON.stringify(results) },
      encoding: "utf8",
    });
    assert.ifError(result.error);
    return result.status;
  }
  const passing = Object.fromEntries(
    needs.map((job) => [job, { result: "success" }]),
  );
  assert.equal(check(passing), 0);
  const filtered = Object.fromEntries(
    needs.map((job) => [
      job,
      { result: job === "changes" ? "success" : "skipped" },
    ]),
  );
  assert.equal(check(filtered), 0);
  for (const job of needs) {
    for (const result of ["failure", "cancelled", "pending", ""]) {
      assert.notEqual(
        check({ ...passing, [job]: { result } }),
        0,
        `${job}: ${result}`,
      );
    }
  }
  assert.notEqual(check({}), 0);
  assert.notEqual(check({ ...passing, changes: { result: "skipped" } }), 0);
});

test("balancing includes untimed specs, is deterministic, and rejects empty plans", () => {
  const files = new Map([
    ["slow.spec.js", 1],
    ["medium.spec.js", 2],
    ["new.spec.js", 3],
    ["fast.spec.js", 1],
  ]);
  const timings = {
    "slow.spec.js": 10000,
    "medium.spec.js": 6000,
    "fast.spec.js": 2000,
    "deleted.spec.js": 90000,
  };
  const plan = balance(files, timings, 2);
  assert.deepEqual(plan, balance(new Map([...files].reverse()), timings, 2));
  assert.deepEqual(
    plan.flatMap((shard) => shard.files).sort(),
    [...files.keys()].sort(),
  );
  assert.equal(
    plan.reduce((sum, shard) => sum + shard.tests, 0),
    7,
  );
  assert.throws(() => balance(files, timings, 5));
  assert.throws(() => balance(files, timings, 0));
  assert.throws(() => discoveredFiles({ suites: [], errors: [] }));
  assert.throws(() =>
    discoveredFiles({ suites: [], errors: [{ message: "broken spec" }] }),
  );
  const filter = new RegExp(fileFilter("a+[1].spec.js"));
  assert.ok(filter.test("/repo/tests/e2e/a+[1].spec.js"));
  assert.ok(!filter.test("/repo/tests/e2e/extra-a+[1].spec.js"));
});

test("shared test helpers count toward each entry file, including nested suites", () => {
  const spec = { file: "../helpers/register.js", tests: [{}, {}] };
  const suites = [
    { file: "a.spec.js", specs: [spec] },
    { file: "b.spec.js", suites: [{ file: spec.file, specs: [spec] }] },
  ];
  assert.deepEqual(
    [...discoveredFiles({ suites })],
    [
      ["a.spec.js", 2],
      ["b.spec.js", 2],
    ],
  );
});

test("all balanced shards cover exactly the real Playwright suite, including base-path, without overlap", () => {
  const require = createRequire(join(root, "web-ui/package.json"));
  const cli = join(
    dirname(require.resolve("@playwright/test/package.json")),
    "cli.js",
  );
  function discover(filters = []) {
    const env = { ...process.env };
    for (const key of Object.keys(env))
      if (key.startsWith("PLAYWRIGHT_JSON_OUTPUT_")) delete env[key];
    const result = spawnSync(
      process.execPath,
      [cli, "test", "--list", "--reporter=json", ...filters],
      {
        cwd: join(root, "web-ui"),
        env,
        encoding: "utf8",
        maxBuffer: 32 * 1024 * 1024,
      },
    );
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
    return JSON.parse(result.stdout);
  }
  function ids(report) {
    const found = [];
    function visit(suite) {
      for (const spec of suite.specs ?? []) {
        for (const test of spec.tests)
          found.push(`${spec.id}:${test.projectName}`);
      }
      for (const child of suite.suites ?? []) visit(child);
    }
    for (const suite of report.suites) visit(suite);
    return found;
  }
  const report = discover();
  const timings = JSON.parse(
    readFileSync(join(root, ".github/e2e-timings.json"), "utf8"),
  );
  const browserJob = ci
    .slice(ci.indexOf("\n  web-ui-e2e-check:") + 1)
    .split(/\n(?=  [\w-]+:\n)/)[0];
  const count = browserJob.match(/shard: \[([^\]]+)\]/)[1].split(",").length;
  const plan = balance(discoveredFiles(report), timings.files, count);
  const expected = ids(report).sort();
  const actual = plan
    .flatMap((shard) => ids(discover(shard.files.map(fileFilter))))
    .sort();
  assert.ok(expected.some((id) => id.endsWith(":base-path")));
  assert.equal(new Set(actual).size, actual.length);
  assert.deepEqual(actual, expected);
});

test("performance runs separately on main and never gates ordinary CI", () => {
  const performance = readFileSync(
    join(root, ".github/workflows/performance.yml"),
    "utf8",
  );
  const job = (name) =>
    performance
      .slice(performance.indexOf(`\n  ${name}:`) + 1)
      .split(/\n(?=  [\w-]+:\n)/)[0];
  assert.match(performance, /push:\s+branches:\s+- main/);
  assert.match(performance, /workflow_dispatch:/);
  assert.doesNotMatch(performance, /pull_request:|merge_group:|workflow_run:/);
  assert.doesNotMatch(ci, /core-performance-/);
  const routes = job("core-performance-routes");
  assert.match(routes, /shard: \[1, 2, 3, 4\]/);
  assert.match(routes, /fail-fast: false/);
  assert.match(routes, /ANX_PERFORMANCE_SHARD: \$\{\{ matrix.shard \}\}/);
  assert.match(routes, /if-no-files-found: error/);
  assert.match(
    routes,
    /name: core-performance-routes-\$\{\{ matrix.shard \}\}/,
  );
  assert.match(
    job("core-performance-coverage"),
    /needs: core-performance-routes/,
  );
  assert.match(job("core-performance-coverage"), /check-performance-shards.py/);
  // Legacy shards discover tests by name; the route matrix stays excluded.
  const legacy = job("core-performance-legacy");
  assert.match(legacy, /shard: \[1, 2, 3, 4\]/);
  assert.match(legacy, /fail-fast: false/);
  assert.match(
    legacy,
    /performance-legacy-shard\.py --shard \$\{\{ matrix\.shard \}\} --shards 4/,
  );
  assert.match(
    readFileSync(join(root, "scripts/performance-legacy-shard.py"), "utf8"),
    /EXCLUDE = \{"\.\/internal\/server": \{"TestPerformanceRoutes"\}\}/,
  );
  for (const name of [
    "core-performance-routes",
    "core-performance-legacy",
    "core-performance-coverage",
  ]) {
    assert.ok(!needs.includes(name));
    assert.ok(performance.includes(`\n  ${name}:`));
    assert.doesNotMatch(job(name), /continue-on-error/);
    assert.doesNotMatch(job(name), /needs.changes/);
  }
});
