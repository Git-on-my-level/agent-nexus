# UI state & transition matrix

`pnpm run test:ui-states` walks every catalogued view through its states and
transitions against a deterministic mocked workspace (no network, no Core
data), at desktop (1440×900) and narrow-laptop (1024×700) sizes, and asserts
the same invariants after every transition.

## Layout

| Path                              | What                                                                                      |
| --------------------------------- | ----------------------------------------------------------------------------------------- |
| `matrix.js`                       | Pure model: validates a view and plans walks covering every transition. Unit-tested.      |
| `invariants.js`                   | Browser checks run after every covered transition (below).                                |
| `runner.js`                       | `defineMatrixTests(view)`: one Playwright test per planned segment per viewport.          |
| `catalog/<view>.js`               | Declarative states + transitions for one area (`setup`, `run`, `check`).                  |
| `fixtures/<view>.js`              | Deterministic seeds and Core-shaped route overrides on top of `helpers/workspaceApiMock`. |
| `../e2e/ui-states/<view>.spec.js` | Four-line entry point per catalog, so Playwright shards and filters by area.              |
| `../unit/uiStatesMatrix.test.js`  | Planner tests, plus structural validation of every catalog without a browser.             |

## Invariants (every covered transition)

- **console** — no `console.error`, `pageerror` or unhandled rejection.
  Deliberate mock 4xx/5xx "Failed to load resource" lines are ignored; the
  state's own check asserts the error panel instead.
- **busy** — nothing visible stays `aria-busy="true"` once the state settles.
- **overflow** — no horizontal document scroll; `layoutAudit.js`
  `page-overflow-x`, `fixed-offscreen` and `occluded-control`.
- **focus** — focus is never on a detached, invisible, or `aria-hidden` /
  `inert` node, and never outside an open `aria-modal` dialog (menus popped
  from the dialog count as inside it).
- **a11y** — a focused axe rule set (`AXE_RULES`): names for buttons, links
  and fields, valid ARIA roles/attributes/children, no nested interactive.

Per-view, per-state or per-transition `invariants: { allowBusy, allowConsole,
layoutIgnore, axeExclude, axe }` relax a check. Use them only for a held
(in-flight) state or a documented false positive, with a comment saying why.

## Writing a catalog

```js
export default {
  id: "inbox",
  title: "Inbox",
  initial: "list",
  async setup(ctx) {
    ctx.api = await installWorkspaceApi(ctx.page, seed());
    await ctx.page.goto(PATH);
  },
  states: { list: { label: "List", check: async ({ page }) => {} } },
  transitions: [
    { id: "open", from: "list", to: "reader", run, check },
    { id: "home", from: ["reader", "error"], to: "list", run },
  ],
};
```

- A state should be history-independent: the planner routes back to it via
  the shortest path after starting a new segment.
- `ctx.api` is the mutable mock: set `api.hold.<name>` to a `deferred()` for
  in-flight states (and stale-response checks), `api.fail.<name>` for errors.
- `ctx.data` hands values (e.g. the element that opened a dialog) from `run`
  to `check`.
- Segments cover at most 10 transitions each so a failure isolates quickly.

Run one area: `pnpm exec playwright test tests/e2e/ui-states/inbox.spec.js`.
Reuse running dev servers locally with `PLAYWRIGHT_REUSE_EXISTING_WEB_UI=1
PLAYWRIGHT_REUSE_EXISTING_CORE=1`.
