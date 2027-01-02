# Source map

- desk/cmd/anx-desk runs the server. desk/cmd/anx is the Desk request client.
- desk/handler.go registers HTTP routes. desk/transition.go applies events.
- desk/stream.go sends GET /v2/{workspace}/inbox/stream, server-sent events that tell
  a human client to refresh. Hosts can reuse ServeInboxStream for many workspaces.
- desk/attachments.go stores PNG, JPEG and WebP images (4 MiB each, six per ask) in
  SQLite. desk/http_attachments.go serves them to one workspace.
- desk/checklist.go validates ask items and requires one verdict for each.
- desk/dashboard.go stores one snapshot per workspace and slug.
  desk/dashboard_history.go keeps its latest 20 generations.
- desk/visuals.go checks the dashboard links and panels attached to asks.
- contracts/visualreport/diff.go compares two snapshots.
- contracts/askrules and contracts/reviewlinks validate questions and evidence.
- contracts/safehttp and contracts/visualreport validate destinations and reports.
- web-ui/src/App.svelte connects the inbox and snapshot viewer.
- scripts/set-version.sh updates VERSION and UI metadata. scripts/release-patch.sh
  tests, commits and tags a local patch release from a clean checkout.
