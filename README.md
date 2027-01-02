# Agent Nexus Thin v2

A Decision Desk for agent questions, human answers and latest-generation dashboard snapshots.
Use a fresh SQLite file. There is no upgrade path for an old server database.

With Go 1.25, Node 24 and pnpm 11.20.0, run

    pnpm install --frozen-lockfile
    make check build
    export ANX_BOOTSTRAP_TOKEN="$(openssl rand -hex 32)"
    export ANX_HUMAN_TOKEN="$(openssl rand -hex 32)"
    ./anx-desk -db desk.db -ui web-ui/dist

Keep the two tokens separate. Save them securely before starting.
Open http://127.0.0.1:8080 with the human token and workspace local.
Open a dashboard by slug. Reload to reconnect. Use a private browser profile
because drafts and pending replies persist locally. Only serve the build directory.
Omit -ui for API only. Keep the listener on loopback and use TLS for remote access.

From desk/ with the bootstrap token in your environment, try

    ANX_DESK_TOKEN="$ANX_BOOTSTRAP_TOKEN" go run ./cmd/anx ask "Ship today?"

Add screenshots with --image PATH[:CAPTION] and --image-role before, after or screen.
Pipe JSON to ask - with an items array to collect approve, defer or reject per item:

    {"title": "Which changes ship?", "items": [
      {"id": "layout", "label": "New layout", "recommended": "approve"},
      {"id": "index", "label": "Drop the old index", "consequence": "Slower search"}]}

Use the same client with dash push SLUG FILE and increasing generation numbers.
See [the map](docs/map.md) for implementation and release details.

## Works well with

Agent Nexus runs standalone as a single Decision Desk and snapshot server. When running a larger agent fleet, it composes cleanly with:

- **[agent-condom (`acdm`)](https://github.com/Git-on-my-level/agent-condom)** — a self-hostable human firewall (`driver = "anx_desk"` built in) that filters routine asks, bounces incomplete ones, and escalates only reserved decisions to your Desk.
- **[Shared Context](https://github.com/Git-on-my-level/shared-context)** — a private Postgres + HTTP MCP hub for shared agent state, dashboard views (`source.ctx`), and optional append-only standing decision ledgers.
