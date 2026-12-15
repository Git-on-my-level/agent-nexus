# Web UI tests

## Commands

- `pnpm run test:unit` — Vitest (`tests/unit/**/*.test.js`, including `*.integration.test.js`)
- `pnpm run test:e2e` — Playwright (separate dev server)

- `pnpm run test:layout` — only the rendering audits (every `*-states.spec.js` plus `layout-sweep.spec.js`)
- `pnpm run test:ui-states` — the UI state & transition matrix (below)

No bundled Chromium? Run against an installed browser: `PLAYWRIGHT_CHANNEL=chrome pnpm run test:e2e`.

## Rendering audits

`tests/helpers/layoutAudit.js` asserts layout invariants from page geometry instead of comparing screenshots, so it can run after every UI transition without baselines:

| Check              | Catches                                                                                             |
| ------------------ | --------------------------------------------------------------------------------------------------- |
| `text-overlap`     | Text painted over other text with no opaque layer between (floating banner with a translucent fill) |
| `occluded-control` | A non-modal floating layer covering a button, link or input                                         |
| `page-overflow-x`  | Horizontal page scroll                                                                              |
| `text-spill`       | Text escaping its bordered/filled box (long ids, tokens, emails)                                    |
| `fixed-offscreen`  | A fixed layer partly outside the viewport                                                           |

- `*-states.spec.js` — one per app area. Each drives its pages through every reachable state (loading, empty, errors, in-flight submits, modals, popovers, banners, long content) at each `AUDIT_VIEWPORTS` size and calls `expectCleanLayout(page, "state name")` after each transition. `access-states.spec.js` is the reference pattern: a mutable mock API with `hold.<endpoint>` (in-flight) and `fail.<endpoint>` (error) switches.
- `layout-sweep.spec.js` — audits every `QA_SCENES` entry from `scripts/qa-visual.mjs`; new QA scenes are covered automatically.
- `LAYOUT_AUDIT_SCREENSHOTS=<dir>` saves a PNG of every audited state for eyeballing what geometry cannot judge.
- When adding UI: add its states to the area spec. Prefer in-flow content or a real modal over floating layers; `pnpm run lint` rejects `fixed` layers whose only background is translucent (`scripts/check-floating-layers.mjs`).
- A false positive can be scoped out with `expectCleanLayout(page, label, { ignore: ["<selector>"] })` or `data-layout-audit-ignore`; leave a comment saying why.

## UI state & transition matrix

`pnpm run test:ui-states` walks every top-level view (Inbox, Watch,
Initiatives, Docs, Agents, and the global chrome: sidebar, command palette,
account menu) through a declarative state machine at 1440x900 and 1024x700.

- `tests/ui-states/catalog.js` — the machine: per view, states (`loading`,
  `ready`, `empty`, `error`, `overlay`, `in-flight`) and `{ from, to, via }`
  transitions. Pure data.
- `tests/ui-states/matrix.js` — validation and a deterministic walk planner
  that takes every transition with as few page loads as possible.
- `tests/unit/uiStateMatrix.test.js` — Vitest: the catalog is sound (every
  state reachable, no dead ends, every `loading` state leaves loading, every
  `error` state recovers, every `overlay` closes), the planner covers it, and
  the catalog agrees with the pure models (`listViewState`, `rankCommands`,
  `pickerGroups`).
- `tests/e2e/ui-states-*.spec.js` — Playwright drivers, one function per state
  (recognise it) and per transition (`from>to`, perform it), over the mocks in
  `tests/helpers/uiStateRoutes.js`. `tests/helpers/uiStateHarness.js` runs the
  planned walks and, after every state, checks: no `console.error`,
  `pageerror`, unhandled rejection, Svelte runtime warning or unexpected 404;
  no horizontal overflow or layout-audit violation; no `aria-busy` region
  left spinning; focus back on a control after an overlay `closes`.

A catalog entry without a driver, or a driver the catalog does not name, fails
at collection. To cover a new flow: add its states and transitions to the
catalog, run the Vitest file, then add a driver for each new key.

## Auth / callback matrix

| Callback route                                     | Workspace resolution                                                  |
| -------------------------------------------------- | --------------------------------------------------------------------- |
| Nested `POST /o/{org}/w/{workspace}/auth/callback` | Slugs from URL params                                                 |
| Root `POST /auth/callback`                         | `workspace_id` via `event.locals.outOfWorkspace.resolveWorkspaceById` |

## Agent vs actor IDs

Fixtures in `tests/fixtures/workspaceAuth.js` include human agent shapes with `agent_id` / `actor_id` combinations used across unit tests.

## Environment

- Hosted behavior is enabled by `ANX_CONTROL_BASE_URL`.
- CP auth in tests uses env token (`ANX_CONTROL_PLANE_DEV_ACCESS_TOKEN`) or cookie token (`anx_cp_dev_access_token`).
- Most unit tests now inject provider mocks (`mockLocalProvider`, `mockHostedProvider`) through `event.locals.outOfWorkspace` instead of mocking legacy helper modules.

- `ANX_UI_DISABLE_REQUEST_LOOP_GUARD=1` (set by `playwright.config.js`) turns off the per-URL navigation-loop guard in `hooks.server.js`; parallel workers loading the same page would otherwise get `request_loop_detected`.

## Which server did the run drive?

`playwright.identity.js` (wired as `globalSetup`) asks each web-ui server for
`/__anx/e2e-identity` — dev/preview middleware from `vite.config.js` — and
aborts before the first spec unless the server was started from this checkout
at the base path this project expects.

`reuseExistingServer` and a pinned `PLAYWRIGHT_PORT` /
`PLAYWRIGHT_BASE_PATH_PORT` only check that _something_ is listening. Without
this guard, a run aimed at another worktree's dev server fails as
`element(s) not found` in whichever specs happen to be selected, which reads as
a regression on the branch under test — SCA-767 was filed as four `main`
regressions on exactly that evidence. Reusing a server from _this_ worktree
still works; only a foreign or swapped one is refused.

After identity verification, setup opens a disposable, mocked workspace on
each server and waits for its Agents heading. This pays for cold client
compilation and hydration before the first spec's assertion budget begins.
`server-readiness.spec.js` holds a client module behind a gate to verify that
listening/serving HTML alone never completes startup, including under `/anx`.

## Report renderer isolation

`scripts/preview-visual-report.mjs` gives each invocation its own temporary
SvelteKit output and Vite dependency cache, pre-optimizes the markdown/chart
dependencies, and removes that directory after stopping the server. It cannot
invalidate modules in the suite's already-running dev server.
The first report request also waits for the optimized dependency modules to
finish loading, so the initial optimizer reload cannot interrupt cold SSR.

The single-report arguments remain supported. `--batch <json>` accepts a
nonempty JSON array of argument arrays, each containing `--report`,
`--observations`, `--output` and optional repeated `--expect-text` arguments.
Sandbox policy applies once to the whole invocation. The template spec uses
one batch, with fresh browser pages and staged input per fixture, so nine
templates need one cold compile. Every fixture still checks its own text and
PNG, and the first failure stops the batch.

## Helpers

- `tests/helpers/pageReady.js` — `waitForAppReady(page)`; use it instead of `waitForLoadState("networkidle")`, which never settles on pages holding the live event stream.
- `tests/helpers/svelteKitRequestEvent.js` — `createFormPostEvent`, `createGetEvent` for minimal `RequestEvent` stubs.

## Documentation

- Product auth overview: [docs/auth.md](../docs/auth.md)
- Provider contract: [docs/out-of-workspace-provider.md](../docs/out-of-workspace-provider.md)
