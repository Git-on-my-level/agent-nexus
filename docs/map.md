# Source map

- desk/cmd/anx-desk runs the server. desk/cmd/anx is the Desk request client.
- desk/handler.go registers HTTP routes. desk/transition.go applies events.
- desk/attachments.go stores PNG, JPEG and WebP images (4 MiB each, six per ask) in
  SQLite. desk/http_attachments.go serves them to one workspace.
- desk/checklist.go validates ask items and requires one verdict for each.
- desk/dashboard.go stores one snapshot per workspace and slug.
- contracts/askrules and contracts/reviewlinks validate questions and evidence.
- contracts/safehttp and contracts/visualreport validate destinations and reports.
- web-ui/src/App.svelte connects the inbox and snapshot viewer.
- scripts/set-version.sh updates VERSION and UI metadata. scripts/release-patch.sh
  tests, commits and tags a local patch release from a clean checkout.
