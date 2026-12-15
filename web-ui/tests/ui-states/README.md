# UI state & transition matrix

Work in progress: a declarative catalog of every top-level view, its reachable
states, and the transitions between them, plus a Playwright runner that drives
each transition against a deterministic mocked workspace and asserts the
cross-cutting invariants (no console errors, no stuck loading, no horizontal
overflow, focus hygiene, no stale-response flashes).
