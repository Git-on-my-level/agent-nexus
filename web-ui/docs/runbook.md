# anx-ui Runbook

This runbook covers local integration and production-like serving for the
workspace-aware `anx-ui`.

## Agent-authored visual reports

Agents can save a versioned, data-only visual report in an ordinary document
revision. The existing Docs reader renders the supported panels and keeps the
source inspectable. See [Visual report authoring](visual-reports.md) for the
format, validation, CLI commands, public dogfood example, and evidence boundaries.

## Configuration

### Browser checks and core-backed Playwright

Run `pnpm -C web-ui run test:e2e` for the full browser suite. The default Playwright config starts an isolated real `anx-core` and UI servers for both the normal mount and `/anx`. `tests/e2e/integration-core-golden-path.spec.js` runs against that core, including actor registration, messages and replies, receipt/review evidence, and Inbox acknowledgement.

Ports come from `playwright.ports.js`: each worktree hashes to its own contiguous block below the OS ephemeral ranges, so parallel checkouts never share a server or a core workspace, while CI keeps its historical ports (4173, 4176, 8000). `PLAYWRIGHT_PORT`, `PLAYWRIGHT_BASE_PATH_PORT`, `PLAYWRIGHT_CORE_PORT` still override individually, and the resolved value is exported so specs read the same port the config starts. Reusing an already-running server is opt-in — `PLAYWRIGHT_REUSE_EXISTING_WEB_UI=1` or `PLAYWRIGHT_REUSE_EXISTING_CORE=1` — because reuse can serve stale SSR or another checkout's build. Local runs cap workers at a quarter of the cores so the dev servers keep up.

CI's `web-ui-e2e-check` runs every spec in both projects across four shards on web UI, core, contract, or shared tooling changes. It disables retries so a failing browser test fails its shard and retains failure traces. The separate `web-ui-visual-check` keeps screenshot baseline comparison and visual-report examples. Capture baselines for text-dense scenes in CI's Playwright image with `make -C web-ui qa-baseline-container QA_ARGS="--scene <name>"` (Docker required); a macOS capture can wrap text differently from the Linux check and fail it.

To target a fresh development core, set `ANX_CORE_BASE_URL` or `PUBLIC_ANX_CORE_BASE_URL` and use `web-ui/playwright.integration.config.js`. Start core and the test process with the same `ANX_BOOTSTRAP_TOKEN`; the golden path consumes it to register its test human. The core and the UI workspace catalog must point to the same runtime.

### Workspace catalog

Canonical runtime config is `ANX_WORKSPACES`.

- Accepts a JSON array or object.
- Each entry needs `organizationSlug`, a workspace `slug`, and a core base URL
  (or set `ANX_DEFAULT_ORGANIZATION` when using object-form `slug -> url` maps).
- Optional fields: `label`, `description`, `publicOrigin`/`public_origin`.
- Set `publicOrigin` to the externally reachable workspace URL when the UI is
  reverse-proxied, mounted under a base path, or otherwise sees loopback
  origins internally. The `anx host enroll` commands Access shows use it as the
  fallback public URL.
- This is the authoritative routing source for self-host and local/dev.

Example:

```bash
export ANX_WORKSPACES='[
  {"organizationSlug":"local","slug":"demo","label":"Demo","coreBaseUrl":"http://127.0.0.1:8000","publicOrigin":"https://workspace.example.test/anx/o/local/w/demo"},
  {"organizationSlug":"local","slug":"ops","label":"Operations","coreBaseUrl":"http://127.0.0.1:8001","publicOrigin":"https://workspace.example.test/anx/o/local/w/ops"}
]'
export ANX_DEFAULT_WORKSPACE=demo
export ANX_DEFAULT_ORGANIZATION=local
```

Route model:

- `/o/:organization/w/:workspace/...` is the canonical UI shape.
- `/` redirects to the last-used workspace when a cookie is set; otherwise to the
  workspace chooser. There is no silent default workspace.
- `/o/:organization/w/:workspace` navigates to Overview after workspace activation
  and identity checks, preserving query parameters and fragments without a page
  reload or an extra history entry.
- Optional mount prefix: set `ANX_UI_BASE_PATH=/anx`
  - External routes become `/anx/o/:organization/w/:workspace/...`
  - `ANX_UI_BASE_PATH` is applied by SvelteKit at dev/build startup, so use the
    intended value when running `./scripts/dev` or `./scripts/build`

Build-time config files:

- `web-ui/.env.build` is read by `svelte.config.js` for `./scripts/dev`,
  `./scripts/build`, and `pnpm run build`
- `web-ui/.env.build.local` layers on top for machine-local overrides
- Shell env wins over file values when both are set
- `.env.build` is gitignored by default; use `git add -f web-ui/.env.build` if
  you intentionally want to commit operator-specific build config

Workspace catalog:

- If `ANX_WORKSPACES` is unset, the static catalog is empty until you configure
  entries (no synthetic default from `ANX_CORE_BASE_URL` alone).
- If neither `ANX_WORKSPACES` nor per-workspace config resolves a `coreBaseUrl`
  for the workspace, **catalog-backed API paths** return **503** (`core_not_configured`)
  instead of being served locally. Run a real core (for example `make serve` /
  `./scripts/e2e-smoke`) or set `ANX_WORKSPACES` / `ANX_CORE_BASE_URL` per
  **Local integration** below.

### Required anx-core endpoints

The UI expects these HTTP endpoints (see `docs/http-api.md` for the full
contract):

- `GET /meta/handshake` (preferred startup compatibility check)
- `GET /version` (fallback)
- `POST /actors`, `GET /actors`
- `POST /auth/passkey/register/options`, `POST /auth/passkey/register/verify`
- `POST /auth/passkey/login/options`, `POST /auth/passkey/login/verify`
- `POST /auth/token`, `GET /agents/me`
- `GET /auth/bootstrap/status`
- `GET /auth/principals`, `POST /auth/principals/{agent_id}/revoke`
- `GET /auth/invites`, `POST /auth/invites`,
  `POST /auth/invites/{invite_id}/revoke`
- `GET /auth/audit`
- `POST /topics`, `GET /topics`, `GET /topics/{topic_id}`,
  `PATCH /topics/{topic_id}`, `GET /topics/{topic_id}/timeline`,
  `GET /topics/{topic_id}/workspace`
- `POST /boards`, `GET /boards`, `GET /boards/{board_id}`,
  `PATCH /boards/{board_id}`, `GET /boards/{board_id}/workspace`
- `POST /boards/{board_id}/cards`, `GET /boards/{board_id}/cards`,
  `GET /boards/{board_id}/cards/{card_id}`,
  `POST /boards/{board_id}/cards/{card_id}/archive|trash`; card patch and
  move go through `/cards/{card_id}`
- `POST /docs`, `GET /docs`, `GET /docs/{document_id}`,
  `PATCH /docs/{document_id}`, `GET /docs/{document_id}/history`
- `POST /artifacts`, `GET /artifacts`, `GET /artifacts/{artifact_id}`,
  `GET /artifacts/{artifact_id}/content`
- `POST /events`, `GET /events/{event_id}`
- `POST /packets/receipts`, `POST /packets/reviews`
- `POST /derived/rebuild` (optional)
- `GET /inbox`, `POST /inbox/{inbox_id}/acknowledge`

### Auth and actor storage

Identity is workspace-scoped.

- **Auth-first model**:
  - Users authenticate via passkey or agent token flows to access workspace routes.
  - Passkey registration creates a new agent with `principal_kind=human`, `auth_method=passkey`.
  - Authenticated writes lock to the principal's linked actor.
  - Unauthenticated users are redirected to `/login`.
- Passkey-authenticated mode:
  - Refresh/session state is carried in a same-origin `Secure`, `HttpOnly`, `SameSite=Lax` cookie per workspace.
  - Browser JavaScript does not read or write refresh tokens.
  - Access tokens stay on the server side and are refreshed through the cookie-backed session endpoint.
  - Browser API calls go through the same-origin BFF/proxy surface.
  - Authenticated writes lock to that workspace's principal actor.

Switching from `/demo/...` to `/ops/...` preserves each workspace's
own auth and actor state independently.

## Local integration

Single core:

```bash
cd ../core
./scripts/dev
```

```bash
cd ../web-ui
ANX_WORKSPACES='[{"slug":"local","label":"Local","coreBaseUrl":"http://127.0.0.1:8000"}]' \
ANX_DEFAULT_WORKSPACE=local \
./scripts/dev
```

With an external mount prefix:

```bash
cd ../web-ui
ANX_WORKSPACES='[{"slug":"local","label":"Local","coreBaseUrl":"http://127.0.0.1:8000"}]' \
ANX_DEFAULT_WORKSPACE=local \
ANX_UI_BASE_PATH=/anx \
./scripts/dev
```

Two cores:

```bash
export ANX_WORKSPACES='[
  {"slug":"demo","label":"Demo","coreBaseUrl":"http://127.0.0.1:8000"},
  {"slug":"ops","label":"Operations","coreBaseUrl":"http://127.0.0.1:8001"}
]'
export ANX_DEFAULT_WORKSPACE=demo
./scripts/dev
```

Integration validation:

```bash
ANX_WORKSPACES='[{"slug":"local","label":"Local","coreBaseUrl":"http://127.0.0.1:8000"}]' \
ANX_DEFAULT_WORKSPACE=local \
./scripts/e2e-with-core
```

Representative **dev fixture** data (boards/cards/docs/events) can be pushed
into a live core with:

```bash
ANX_CORE_BASE_URL=http://127.0.0.1:8000 \
node ./scripts/seed-core-from-mock.mjs
```

Select an alternate dev seed scenario with `ANX_DEV_SEED_SCENARIO`, for example:

```bash
ANX_CORE_BASE_URL=http://127.0.0.1:8000 \
ANX_DEV_SEED_SCENARIO=kids-lemonade-stand \
node ./scripts/seed-core-from-mock.mjs
```

`kids-lemonade-stand` is chapter-aware: web dev seeding applies all checked-in
chapters in sequence by default, so the workspace includes the board, cards,
message history, and document revision history from the full scenario.

With **`make serve`** (or matching env), the seed also writes **`web-ui/.dev/local-identities.json`**
(gitignored) when `ANX_DEV_SEED_IDENTITIES=1`, core has `ANX_BOOTSTRAP_TOKEN`, and
`ANX_DEV_REGISTER_LINKED_ACTORS=1` on anx-core. The sidebar **Fixture persona**
control then switches cookie-backed sessions among seeded principals.

Primary Tasks UI entry points:

- `/:workspace/tasks`
- `/:workspace/tasks?view=board`
- `/:workspace/tasks/:workId`

`/:workspace/work` redirects to Tasks. The Tasks board persists Nexus-owned
drops through `cards.move` and `GET /boards/{board_ref}` for the concurrency
token. `/boards` is not an operator destination.

## Packaging and serving

Build distributable assets:

```bash
./scripts/build
```

Example build config file:

```bash
cat > .env.build <<'EOF'
ANX_UI_BASE_PATH=/anx ADAPTER=node
EOF
```

`./scripts/build` defaults to `ADAPTER=node`, producing a Node.js server at
`build/index.js`. Override with `ADAPTER=auto` if targeting a platform-specific
adapter (Vercel, Cloudflare, etc.), but note that bare-metal and reverse-proxied
deployments require the Node adapter for server-side proxy and hook support.

Serve the built UI:

```bash
ANX_WORKSPACES='[
  {"slug":"demo","label":"Demo","coreBaseUrl":"http://127.0.0.1:8000"},
  {"slug":"ops","label":"Operations","coreBaseUrl":"http://127.0.0.1:8001"}
]' \
ANX_DEFAULT_WORKSPACE=demo \
./scripts/serve
```

`./scripts/serve` runs `node build/index.js` and fails fast if the Node adapter
build is missing. Run `./scripts/build` first.

`ORIGIN` defaults to `http://${HOST}:${PORT}`. Set it explicitly when serving
behind TLS or a reverse proxy on a different hostname, e.g.
`ORIGIN=https://workspace.example.com`.

**Do not use `vite preview` for production-like deployments.** `vite preview` is
a static preview server that does not execute SvelteKit server hooks or
server-side proxy logic. Requests to `/meta/handshake` and all proxied core API
traffic will fail (typically returning `200 OK` with an empty body) because the
server-side routing in `hooks.server.js` is not active.

## Reverse proxy shape

Recommended production shape: one UI process, many core processes, path-prefix
entrypoint at the edge.

Example Caddy config for external URLs like
`https://workspace.example.com/anx/demo/...`:

```caddy
workspace.example.com {
  redir /anx /anx/ 301

  route /anx/* {
    reverse_proxy 127.0.0.1:4173
  }
}
```

Configure the UI with `ANX_UI_BASE_PATH=/anx` when building or running the dev
server. The reverse proxy must preserve `/anx` so SvelteKit can route and
generate links under the configured base path. The UI server then proxies API
traffic to the matching `anx-core` from `ANX_WORKSPACES`. Core instances do not
need to be internet-exposed.

Use `route`, not `handle`, for base-path proxy blocks. In Caddy, `handle`
blocks imported from separate snippet files can be auto-grouped as mutually
exclusive handlers, which can produce silent `200 OK` empty-body `NOP`
responses when another imported `handle` or `handle_path` block wins first.
Keep the `/anx/*` proxy block in the main Caddyfile, or verify with
`caddy adapt --config Caddyfile | jq` that the generated route does not include
a `group` field.

## Content Security Policy and Security Headers

The UI enforces strict security headers on all document navigation responses to
protect against XSS and injection attacks.

### Headers applied by default

On HTML document responses (not API/JSON responses), the UI sets:

- `Content-Security-Policy`: Restricts resource loading to approved sources
- `X-Frame-Options: DENY`: Prevents clickjacking via iframes
- `X-Content-Type-Options: nosniff`: Prevents MIME type sniffing
- `Referrer-Policy: strict-origin-when-cross-origin`: Limits referrer leakage

### Content Security Policy directives

The CSP is configured in `src/hooks.server.js` with these directives:

```
default-src 'self';
script-src 'self';
style-src 'self' 'unsafe-inline';
img-src 'self' blob: data:;
font-src 'self' data:;
connect-src 'self';
frame-ancestors 'none';
base-uri 'self';
form-action 'self';
object-src 'none';
```

Key allowances:

- `'unsafe-inline'` in `style-src` is required for Tailwind CSS and dynamic
  styling. This is a common trade-off for utility-first CSS frameworks.
- `blob:` and `data:` in `img-src` support local previews and inline icons
  without letting stored markdown trigger direct browser requests to arbitrary
  remote image origins. Add trusted image origins through
  `ANX_UI_CSP_IMG_SRC_EXTRA` only when an operator explicitly needs them.
- `connect-src 'self'` permits same-origin API calls to the UI server, which
  then proxies to `anx-core` instances.

### Reverse proxy considerations

When deploying behind a reverse proxy (Caddy, nginx, Cloudflare, etc.):

1. **Do not strip CSP headers**: The reverse proxy should preserve the
   `Content-Security-Policy` header set by the UI server.

2. **Avoid header injection**: Configure the proxy to merge rather than replace
   security headers. For example, in nginx:

   ```nginx
   # Good: proxy passes headers through
   proxy_pass http://127.0.0.1:4173;

   # Bad: overwrites UI security headers
   add_header Content-Security-Policy "...";
   ```

3. **Do not add additional `'unsafe-*'` directives**: If you must adjust the CSP
   for organizational requirements, avoid adding `'unsafe-eval'` or additional
   `'unsafe-inline'` directives, as these significantly weaken XSS protections.

4. **TLS considerations**: The CSP assumes TLS in production. If the proxy
   terminates TLS, ensure it forwards `https://` URLs to the UI so `connect-src
'self'` resolves correctly.

### Cloudflare Zero Trust and injected resources

Cloudflare products such as Access and Web Analytics can inject additional
browser resources into HTML responses. With the default strict UI CSP, those
resources will be blocked unless you explicitly allow them.

Supported runtime overrides:

- `ANX_UI_CSP_SCRIPT_SRC_EXTRA`
- `ANX_UI_CSP_STYLE_SRC_EXTRA`
- `ANX_UI_CSP_IMG_SRC_EXTRA`
- `ANX_UI_CSP_FONT_SRC_EXTRA`
- `ANX_UI_CSP_CONNECT_SRC_EXTRA`
- `ANX_UI_CSP_MANIFEST_SRC_EXTRA`

Each variable accepts a whitespace- or comma-separated list of additional CSP
sources appended to that directive.

Example for a Cloudflare Access + Web Analytics deployment:

```bash
ANX_UI_CSP_SCRIPT_SRC_EXTRA="https://static.cloudflareinsights.com 'sha256-<inline-script-hash-from-browser-console>'" \
ANX_UI_CSP_CONNECT_SRC_EXTRA="https://cloudflareinsights.com" \
ANX_UI_CSP_MANIFEST_SRC_EXTRA="https://example.cloudflareaccess.com" \
./scripts/serve
```

Notes:

- The inline script hash is tenant-dependent. Copy the exact `sha256-...` value
  reported by the browser CSP error for your Access-injected inline script.
- Prefer explicit hashes or host allowlists over adding `'unsafe-inline'` to
  `script-src`.
- If you do not need Cloudflare Web Analytics automatic injection, disabling it
  at Cloudflare is tighter than broadening the app CSP.

### Testing CSP in production

Use browser developer tools or online CSP evaluators to verify:

1. CSP header is present on HTML responses
2. No CSP violations appear in browser console
3. Legitimate resources (scripts, styles, images) load correctly

The e2e test suite includes CSP validation in `tests/e2e/csp.spec.js`.

## WebAuthn and hostname/origin limits

WebAuthn is host/origin sensitive, not path sensitive.

- Sharing one hostname across many workspaces is fine for browser passkey
  ceremonies.
- That does not create shared auth state across independent cores. `anx-ui`
  stores auth per workspace and each `anx-core` still validates its own tokens.
- If core is configured with explicit `ANX_WEBAUTHN_ORIGIN` or
  `ANX_WEBAUTHN_RPID`, the browser must open the UI on that exact hostname.
- Alternate hostnames such as `localhost`, `127.0.0.1`, Tailscale names, or raw
  IPs may fail if they do not match the configured RP ID/origin.

## Troubleshooting

### Core unavailable

Symptoms:

- Startup compatibility checks fail for one workspace.
- UI shows `core_unreachable` for workspace-scoped traffic.
- `./scripts/e2e-with-core` fails health checks.

Actions:

1. Confirm the target core is running.
2. Verify the exact upstream URL:
   `curl -fsS http://127.0.0.1:8000/meta/handshake`
3. Verify the matching workspace entry in `ANX_WORKSPACES`.

### Wrong workspace mapping

Symptoms:

- One workspace works and another consistently 404s/503s.
- Requests fail with `workspace_not_configured` or `workspace_header_required`.

Actions:

1. Confirm the UI URL includes a valid workspace slug.
2. Confirm `ANX_WORKSPACES` contains that slug.
3. Keep core base URLs as bare origins, not path-prefixed URLs.

### WebAuthn failures on one hostname but not another

Actions:

1. Open the UI on the hostname expected by core.
2. Check forwarded host/origin handling at the reverse proxy.
3. Do not assume path-prefix routing changes WebAuthn identity boundaries.

## Ref links

`/o/{org}/w/{workspace}/r/{ref}` opens any typed ref (for example
`/r/card:launch-plan`) on its page; the mapping lives in `src/lib/refRoute.js`
and the table in `docs/anx-ui-spec.md`. A signed-out reader returns to the same
link after sign-in. Unknown or invisible refs render a not-found page in the
workspace shell; nothing redirects off-origin. Covered by
`tests/unit/refRoute.test.js` and `tests/e2e/ref-route.spec.js`.

## Shared task participation

Task details read `GET /work/{card_ref}/participants` through the generated
client. The agent detail page reads only the first eight distinct current/recent
task refs already present in its detail response, then filters shared records by
agent ID. It is explicitly a partial view, not a global session inventory.

- Concurrent sessions remain separate task-scoped rows, including sessions from
  the same agent. Agent-page counts are task participations, not unique sessions
  across tasks. No private session read or registration is performed.
- Reads use at most three concurrent tasks, three 100-record pages per task, a
  ten-second instance-local cache, and coalesced in-flight requests. The cache is
  replaced on workspace or authenticated actor changes. Old scopes stop queued
  reads and cursor pagination when replaced or unmounted. Cursor or access limits
  remain visible; unavailable reads clear previous active counts and never show
  raw service errors.
- Visible pages refresh every 30 seconds. Activity also expires locally every
  five seconds against the server-provided expiry. Stale reports are not proof
  of offline status. Activity, closed sessions, and finished runs never assign,
  move, or complete tasks.
- The evidence handoff summary uses existing task observations and preserves
  reporter attribution, reported/uncertain/verified standing, and failed-latest-
  read context. Participation is not completion evidence.

Focused regression coverage: `tests/unit/taskParticipation.test.js`,
`tests/unit/TaskParticipation.test.js`, and `tests/e2e/participation.spec.js`.
The browser spec covers concurrent, stale, closed, inaccessible, recovered, and
agent-scoped views at desktop, tablet, and mobile widths using synthetic API
responses. Run it with the existing Playwright configuration and a supported
browser before qualifying a release.

## Reliable list loading

Inbox, Overview and Tasks retain successful display snapshots per organization,
workspace and reader. The browser stores a versioned cache with at most twelve
entries and two million UTF-16 code units; oversized entries are evicted. Entries
expire after one day, revalidate on navigation, and clear on sign-out or a change
of authenticated principal. Storage denial and quota errors fall back to memory.
These snapshots are display data, never authorization or mutation inputs.
An authorization denial (401/403) revokes the reader's workspace snapshots and
clears mounted views, including when the denial comes from the sidebar or an
incremental read. Pending reads cannot restore revoked data. Confirmed Inbox
responses, decision answers and archives update persisted snapshots immediately;
reads started before those confirmations cannot overwrite them.

An initial read allows 45 seconds so an idle backend can wake without the client
aborting after five seconds. Network failures and HTTP 502/503/504 retry after
1, 2, 4 and then at most 8 seconds. Retries share a 30-second failure window,
including outstanding attempts; subsequent attempts cannot extend it. A stalled
initial read therefore surfaces an error at 45 seconds, while repeated fast
failures surface after about 30 seconds. Other HTTP failures surface immediately.
Cached rows or count-sized skeletons stay visible through failures. Reads cancel
on navigation, and events arriving during a read coalesce into one follow-up.
Only reads use this policy; writes and authentication exchanges never auto-replay.

Keep upstream readiness/wake budgets below the initial client allowance. Inspect
backend readiness and response timing before adding warm-up requests: startup
storage initialization already finishes before HTTP listens, and extra Inbox
reads compete with the first real read. This client policy does not replace a
deployment warm-up or establish a cause for production cold-read latency.

Access and the Agents empty state share the Connect an agent panel. Approve enrollment and edit the derived agent’s Permissions in Access.
