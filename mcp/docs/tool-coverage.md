# MCP Tool Coverage

Generated from `contracts/gen/meta/commands.json` and `mcp/policy/default_tool_policy.yaml`.

- Command count: 296
- Contract version: 0.6.0
- OpenAPI version: 3.1.0

## Counts by Group

| Group | Commands |
| --- | --- |
| access | 1 |
| actors | 2 |
| adapters | 5 |
| agent | 11 |
| agents | 4 |
| artifacts | 10 |
| ask | 7 |
| asks | 5 |
| attention | 2 |
| auth | 23 |
| boards | 13 |
| bridge | 9 |
| brief | 2 |
| cards | 14 |
| deliveries | 3 |
| derived | 1 |
| docs | 20 |
| events | 9 |
| git | 5 |
| home | 2 |
| hook | 1 |
| host | 18 |
| inbox | 19 |
| integrations | 7 |
| lease | 4 |
| meta | 9 |
| notifications | 2 |
| ops | 3 |
| orient | 1 |
| overview | 2 |
| plan | 2 |
| policy | 6 |
| ref-edges | 1 |
| refs | 1 |
| report | 2 |
| rulings | 8 |
| runs | 3 |
| secret | 6 |
| series | 4 |
| sessions | 2 |
| sync | 3 |
| threads | 5 |
| topics | 10 |
| usage | 1 |
| wake | 2 |
| watch | 1 |
| where | 1 |
| work | 20 |
| workspace | 4 |

## Counts by Classification

| Classification | Commands |
| --- | --- |
| exposed_read | 85 |
| exposed_write | 75 |
| gated_admin | 33 |
| gated_sensitive | 11 |
| unsupported_bootstrap_auth | 9 |
| unsupported_interactive | 14 |
| unsupported_other | 36 |
| unsupported_shell_shaped | 27 |
| unsupported_streaming | 6 |

## Counts by Surface

| Surface | Commands | Rule |
| --- | --- | --- |
| standalone default | 160 | exposed_read + exposed_write + adapted |
| hosted default | 59 | explicit read-only private-app allowlist |
| gated | 44 | requires explicit admin/sensitive policy scope |
| adapted | 0 | provider compatibility adapters |
| unsupported | 92 | not represented as direct MCP tools in v1 |

## Command Inventory

| Command | Group | Method | Path | Classification | Reason |
| --- | --- | --- | --- | --- | --- |
| access.index.status | access | GET | /auth/access/index | gated_admin | private access index mode and scan status are administrative and human-only |
| actors.create | actors | POST | /actors | unsupported_bootstrap_auth | dev-only actor registration is not an MCP auth path |
| actors.list | actors | GET | /actors | gated_admin | actor inventory is auth-administrative |
| adapters.declare | adapters | POST | /adapters | gated_admin | Explicitly grant a host agent permission to write named series; core rechecks administration transactionally. |
| adapters.delete | adapters | DELETE | /adapters/{name} | gated_admin | Delete declared series history; requires current workspace administration. |
| adapters.list | adapters | GET | /adapters | gated_admin | Inspect explicitly declared series grants; administration is required by core. |
| adapters.revoke | adapters | POST | /adapters/{name}/revoke | gated_admin | Withdraw a series grant; requires current workspace administration. |
| adapters.token | adapters | POST | /adapters/{name}/token | gated_sensitive | Return a short-lived credential for the owning enrolled agent; never expose by default. |
| agent.handoffs.ack | agent | POST | /agent-handoffs/{handoff_id}/ack | unsupported_other | Addressed handoffs are available through the CLI and workspace API; MCP exposure requires separate qualification. |
| agent.handoffs.get | agent | GET | /agent-handoffs/{handoff_id} | unsupported_other | Addressed handoffs are available through the CLI and workspace API; MCP exposure requires separate qualification. |
| agent.handoffs.send | agent | POST | /agent-handoffs | unsupported_other | Addressed handoffs are available through the CLI and workspace API; MCP exposure requires separate qualification. |
| agent.inbox.answers.read | agent | POST | /agent-inbox/answers/read | exposed_write | ordinary authenticated agent per-answer read state write |
| agent.inbox.asks.list | agent | GET | /agent-inbox/asks | exposed_read | requester-scoped, keyset-paginated human attention inbox projection |
| agent.inbox.subscribe | agent | POST | /agent-inbox/subscriptions | unsupported_other | Ask delivery is available through the CLI and HTTP API; MCP exposure requires separate qualification |
| agent.notification-receipts.stream | agent | GET | /stream/agent-notification-receipts | unsupported_streaming | SSE stream needs a bounded read adapter before MCP exposure |
| agent.notifications.dismiss | agent | POST | /agent-notifications/dismiss | exposed_write | ordinary authenticated agent notification state write |
| agent.notifications.list | agent | GET | /agent-notifications | exposed_read | bounded authenticated agent notification projection |
| agent.notifications.read | agent | POST | /agent-notifications/read | exposed_write | ordinary authenticated agent notification state write |
| agent.wakeups.stream | agent | GET | /stream/agent-wakeups | unsupported_streaming | SSE stream needs a bounded read adapter before MCP exposure |
| agents.get | agents | GET | /agents/{agent_id} | exposed_read | agent roster detail is workspace presence data |
| agents.list | agents | GET | /agents | exposed_read | agent roster is workspace presence data |
| agents.me.get | agents | GET | /agents/me | exposed_read | authenticated caller self-inspection |
| agents.me.presence | work | PATCH | /agents/me/presence | exposed_write | an agent may report its current task and progress note |
| agents.stream | agents | GET | /stream/agents | unsupported_streaming | ephemeral roster SSE needs a bounded read adapter before MCP exposure |
| artifacts.archive | artifacts | POST | /artifacts/{artifact_id}/archive | exposed_write | ordinary reversible artifact lifecycle write |
| artifacts.attachments.create | artifacts | POST | /artifacts/attachments | unsupported_shell_shaped | multipart binary upload needs a dedicated MCP content adapter |
| artifacts.content | artifacts | GET | /artifacts/{artifact_id}/content | exposed_read | artifact content read; executor must bound and redact output |
| artifacts.create | artifacts | POST | /artifacts | exposed_write | ordinary artifact creation through workspace API |
| artifacts.get | artifacts | GET | /artifacts/{artifact_id} | exposed_read | artifact metadata read |
| artifacts.list | artifacts | GET | /artifacts | exposed_read | artifact inventory read |
| artifacts.purge | artifacts | POST | /artifacts/{artifact_id}/purge | gated_sensitive | permanent deletion is destructive |
| artifacts.restore | artifacts | POST | /artifacts/{artifact_id}/restore | exposed_write | ordinary reversible artifact lifecycle write |
| artifacts.trash | artifacts | POST | /artifacts/{artifact_id}/trash | exposed_write | ordinary reversible artifact lifecycle write |
| artifacts.unarchive | artifacts | POST | /artifacts/{artifact_id}/unarchive | exposed_write | ordinary reversible artifact lifecycle write |
| asks.batch.create | ask | POST | /asks/batch | unsupported_other | Ask batch filing is available through the CLI and HTTP API; MCP exposure requires separate qualification |
| asks.delivery | asks | POST | /asks/{ask_id}/delivery | unsupported_other | Ask delivery is available through the CLI and HTTP API; MCP exposure requires separate qualification |
| asks.get | asks | GET | /asks/{ask_id} | unsupported_other | Ask delivery is available through the CLI and HTTP API; MCP exposure requires separate qualification |
| asks.lint | ask | POST | /ask-lint | unsupported_other | Draft checking is available through the CLI and workspace API. |
| asks.policy.confirm | policy | POST | /ask-policy/{version}/confirm | unsupported_other | Policy versions are confirmed through the human review workflow. |
| asks.policy.edit | policy | PUT | /ask-policy | unsupported_other | Direct policy edits require a human principal through the workspace API. |
| asks.policy.history | policy | GET | /ask-policy/versions | unsupported_other | Policy revision history is available through the CLI and workspace API. |
| asks.policy.propose | policy | POST | /ask-policy/propose | unsupported_other | Use the CLI proposal workflow to collect evidence and file a merge patch. |
| asks.policy.reject | policy | POST | /ask-policy/{version}/reject | unsupported_other | Policy versions are rejected through the human review workflow. |
| asks.policy.show | policy | GET | /ask-policy | unsupported_other | Workspace filing policy is available through the CLI and workspace API. |
| asks.presentation.get | ask | GET | /asks/{ask_id}/presentation | exposed_read | Scoped point read of ask presentation and concurrency token. |
| asks.resolve | ask | POST | /asks/{ask_id}/resolve | gated_admin | answers under a ruling require a live grant |
| asks.retire | ask | POST | /asks/{ask_id}/retire | exposed_write | Current curator authorization, resource visibility, atomic withdrawal or fenced undo, and replay. |
| asks.retire_by_subject_key | asks | POST | /asks/retire | unsupported_other | Bulk retirement by subject_key is for external adapters through the CLI and HTTP API; MCP exposure requires separate qualification |
| asks.revise | ask | POST | /asks/{ask_id}/revise | exposed_write | Strict presentation allowlist, current curator authorization, concurrency and atomic replay. |
| asks.stream | asks | GET | /stream/asks/{ask_id} | unsupported_streaming | SSE stream needs a bounded read adapter before MCP exposure |
| asks.subscribe | asks | POST | /asks/{ask_id}/subscriptions | unsupported_other | Ask delivery is available through the CLI and HTTP API; MCP exposure requires separate qualification |
| asks.triage | ask | POST | /asks/{ask_id}/triage | gated_admin | ask triage requires a live grant |
| attention.changes | attention | GET | /attention/changes | exposed_read | Bounded principal-scoped dashboard changes without advancing visit markers. |
| attention.visits | attention | POST | /attention/visits | exposed_write | Advance only the authenticated agent's own dashboard visit marker. |
| auth.access-requests.approve | auth | POST | /auth/access-requests/{request_id}/approve | unsupported_interactive | human-only privileged grant approval requires human judgment |
| auth.access-requests.deny | auth | POST | /auth/access-requests/{request_id}/deny | unsupported_interactive | human-only privileged grant denial requires human judgment |
| auth.access-requests.list | auth | GET | /auth/access-requests | unsupported_interactive | human-only pending access inventory |
| auth.access-requests.request | auth | POST | /auth/access-requests | exposed_write | self-scoped grant request (access.admin, asks.triage, asks.answer_under_ruling); approval remains human-only |
| auth.access-requests.summary | auth | GET | /auth/access/summary | unsupported_interactive | human-only pending access inventory count |
| auth.admins.grant | auth | POST | /auth/admins/{principal_id}/grant | gated_admin | delegating auth-admin requires a human principal |
| auth.admins.list | auth | GET | /auth/admins | gated_admin | explicit agent grant inventory is administrative |
| auth.admins.revoke | auth | POST | /auth/admins/{principal_id}/revoke | gated_admin | withdrawing auth-admin requires a human principal |
| auth.audit.list | auth | GET | /auth/audit | gated_admin | auth audit inventory is administrative |
| auth.bootstrap.status | auth | GET | /auth/bootstrap/status | unsupported_bootstrap_auth | bootstrap status is part of registration ceremony |
| auth.grants.set | auth | PUT | /auth/principals/{principal_id}/grants | gated_admin | only a human can change agent permissions |
| auth.invites.create | auth | POST | /auth/invites | gated_admin | invite issuance is administrative |
| auth.invites.list | auth | GET | /auth/invites | gated_admin | invite inventory is administrative |
| auth.invites.revoke | auth | POST | /auth/invites/{invite_id}/revoke | gated_admin | invite revocation is administrative |
| auth.passkey.dev.login | auth | POST | /auth/passkey/dev/login | unsupported_bootstrap_auth | dev-only passkey bypass is not an MCP auth path |
| auth.passkey.dev.register | auth | POST | /auth/passkey/dev/register | unsupported_bootstrap_auth | dev-only passkey bypass is not an MCP auth path |
| auth.passkey.login.options | auth | POST | /auth/passkey/login/options | unsupported_interactive | WebAuthn ceremony requires interactive browser mediation |
| auth.passkey.login.verify | auth | POST | /auth/passkey/login/verify | unsupported_interactive | WebAuthn ceremony requires interactive browser mediation |
| auth.passkey.register.options | auth | POST | /auth/passkey/register/options | unsupported_interactive | WebAuthn ceremony requires interactive browser mediation |
| auth.passkey.register.verify | auth | POST | /auth/passkey/register/verify | unsupported_interactive | WebAuthn ceremony requires interactive browser mediation |
| auth.principals.list | auth | GET | /auth/principals | gated_admin | principal inventory is administrative |
| auth.principals.revoke | auth | POST | /auth/principals/{principal_id}/revoke | gated_admin | principal revocation is administrative and disabling |
| auth.token | auth | POST | /auth/token | unsupported_bootstrap_auth | raw token exchange is not exposed as an MCP tool |
| boards.archive | boards | POST | /boards/{board_id}/archive | exposed_write | ordinary reversible board lifecycle write |
| boards.cards.batch_add | boards | POST | /boards/{board_id}/cards/batch | exposed_write | ordinary board card creation |
| boards.cards.get | boards | GET | /boards/{board_id}/cards/{card_id} | exposed_read | board-scoped card read |
| boards.cards.list | boards | GET | /boards/{board_id}/cards | exposed_read | paged board card inventory; follow next_cursor |
| boards.create | boards | POST | /boards | exposed_write | ordinary board creation |
| boards.get | boards | GET | /boards/{board_id} | exposed_read | board read |
| boards.list | boards | GET | /boards | exposed_read | paged board inventory; summaries do not hydrate every card |
| boards.patch | boards | PATCH | /boards/{board_id} | exposed_write | ordinary board update with concurrency controls |
| boards.purge | boards | POST | /boards/{board_id}/purge | gated_sensitive | permanent deletion is destructive |
| boards.restore | boards | POST | /boards/{board_id}/restore | exposed_write | ordinary reversible board lifecycle write |
| boards.trash | boards | POST | /boards/{board_id}/trash | exposed_write | ordinary reversible board lifecycle write |
| boards.unarchive | boards | POST | /boards/{board_id}/unarchive | exposed_write | ordinary reversible board lifecycle write |
| boards.workspace | boards | GET | /boards/{board_id}/workspace | exposed_read | bounded board workspace projection |
| bridge.add | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.doctor | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.install | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.reconcile | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.remove | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.run | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.start | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.status | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| bridge.stop | bridge | LOCAL |  | unsupported_shell_shaped | host service and execution registration stay on the local CLI |
| brief.decisions.get | brief | GET | /brief/decisions/{ask_id} | unsupported_other | Decide reads one open ask the brief cap left out. Agents keep using brief.get. |
| brief.decisions.list | brief | GET | /brief/decisions | unsupported_other | Decide pages open asks past the brief cap. Agents keep using brief.get. |
| brief.get | orient | GET | /brief | exposed_read | brief.v1: the caller's decisions, initiatives against promises, own asks and answers. |
| cards.archive | cards | POST | /cards/{card_id}/archive | exposed_write | ordinary reversible card lifecycle write |
| cards.create | cards | POST | /cards | exposed_write | ordinary card creation |
| cards.get | cards | GET | /cards/{card_id} | exposed_read | card read |
| cards.list | cards | GET | /cards | exposed_read | paged card inventory; follow next_cursor when limit is set |
| cards.move | cards | POST | /cards/{card_id}/move | exposed_write | ordinary card board-position write |
| cards.patch | cards | PATCH | /cards/{card_id} | exposed_write | ordinary card update with concurrency controls |
| cards.purge | cards | POST | /cards/{card_id}/purge | gated_sensitive | permanent deletion is destructive |
| cards.restore | cards | POST | /cards/{card_id}/restore | exposed_write | ordinary reversible card lifecycle write |
| cards.revisions.create | cards | POST | /cards/{card_id}/revisions | exposed_write | ordinary card revision creation |
| cards.revisions.diff | cards | GET | /cards/{card_id}/revisions/{revision_id}/diff | exposed_read | bounded line diff between two card revisions |
| cards.revisions.get | cards | GET | /cards/{card_id}/revisions/{revision_id} | exposed_read | card revision read |
| cards.revisions.list | cards | GET | /cards/{card_id}/revisions | exposed_read | card revision inventory read |
| cards.timeline | cards | GET | /cards/{card_id}/timeline | exposed_read | bounded card timeline projection |
| cards.trash | cards | POST | /cards/{card_id}/trash | exposed_write | ordinary reversible card lifecycle write |
| deliveries.claim | deliveries | POST | /deliveries/claim | unsupported_other | Delivery claims belong to the owning adapter's runtime, not an MCP tool call |
| deliveries.list | deliveries | GET | /deliveries | exposed_read | The caller's own queued notifications and wake deliveries, bounded by limit. |
| deliveries.receipt | deliveries | POST | /deliveries/{delivery_id}/receipt | unsupported_other | Delivery receipts belong to the owning adapter's runtime, not an MCP tool call |
| derived.rebuild | derived | POST | /derived/rebuild | gated_admin | projection rebuild is maintenance/ops |
| docs.archive | docs | POST | /docs/{document_id}/archive | exposed_write | ordinary reversible document lifecycle write |
| docs.comments.create | docs | POST | /docs/{document_id}/comments | exposed_write | ordinary document comment write for cross-host knowledge |
| docs.comments.delete | docs | DELETE | /docs/{document_id}/comments/{comment_id} | exposed_write | author delete of a document comment |
| docs.comments.list | docs | GET | /docs/{document_id}/comments | exposed_read | document comment thread read |
| docs.comments.reply | docs | POST | /docs/{document_id}/comments/{comment_id}/replies | exposed_write | ordinary document comment reply write |
| docs.comments.update | docs | PATCH | /docs/{document_id}/comments/{comment_id} | exposed_write | author edit of a document comment |
| docs.create | docs | POST | /docs | exposed_write | ordinary document creation |
| docs.get | docs | GET | /docs/{document_id} | exposed_read | document read |
| docs.lifecycle_many | docs | POST | /docs/lifecycle | unsupported_other | bulk lifecycle transport for the web UI; agents use the single-document lifecycle tools |
| docs.list | docs | GET | /docs | exposed_read | document inventory read |
| docs.patch | docs | PATCH | /docs/{document_id} | exposed_write | ordinary document update with concurrency controls |
| docs.purge | docs | POST | /docs/{document_id}/purge | gated_sensitive | permanent deletion is destructive |
| docs.put | docs | PUT | /docs/{document_id} | exposed_write | idempotent document create-or-replace by handle |
| docs.restore | docs | POST | /docs/{document_id}/restore | exposed_write | ordinary reversible document lifecycle write |
| docs.revisions.create | docs | POST | /docs/{document_id}/revisions | exposed_write | ordinary document revision creation |
| docs.revisions.get | docs | GET | /docs/{document_id}/revisions/{revision_id} | exposed_read | document revision read |
| docs.revisions.list | docs | GET | /docs/{document_id}/revisions | exposed_read | document revision inventory read |
| docs.search | docs | GET | /docs/search | exposed_read | document full-text search over title, body, and comments |
| docs.trash | docs | POST | /docs/{document_id}/trash | exposed_write | ordinary reversible document lifecycle write |
| docs.unarchive | docs | POST | /docs/{document_id}/unarchive | exposed_write | ordinary reversible document lifecycle write |
| events.archive | events | POST | /events/{event_id}/archive | exposed_write | ordinary reversible event lifecycle write |
| events.create | events | POST | /events | exposed_write | ask withdrawal is an agent write restricted by the server to the requester's own open asks |
| events.get | events | GET | /events/{event_id} | exposed_read | event read |
| events.lifecycle_many | events | POST | /events/lifecycle | unsupported_other | bulk lifecycle transport for the web UI; agents use the single-event lifecycle tools |
| events.list | events | GET | /events | exposed_read | bounded event inventory read |
| events.restore | events | POST | /events/{event_id}/restore | exposed_write | ordinary reversible event lifecycle write |
| events.stream | events | GET | /stream/events | unsupported_streaming | SSE stream needs a bounded read adapter before MCP exposure |
| events.trash | events | POST | /events/{event_id}/trash | exposed_write | ordinary reversible event lifecycle write |
| events.unarchive | events | POST | /events/{event_id}/unarchive | exposed_write | ordinary reversible event lifecycle write |
| git.binding.export | git | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| git.disable | git | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| git.enable | git | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| git.status | git | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| git.sync | git | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| home.read | home | POST | /home/read | exposed_write | ordinary home read-marker write |
| home.unread | home | GET | /home/unread | exposed_read | home unread projection |
| hook | hook | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| hosts.agents.archive | host | POST | /hosts/{host_id}/agents/{agent_name}/archive | gated_admin | human-only; archiving a persona revokes its credentials |
| hosts.agents.restore | host | POST | /hosts/{host_id}/agents/{agent_name}/restore | gated_admin | human-only; restoring a persona re-enables a reserved identity |
| hosts.bridge_status | host | POST | /hosts/bridge-status | exposed_read | bounded workspace-local host liveness and job coverage read |
| hosts.bridge.check_in | host | POST | /hosts/{host_id}/bridge/check-in | unsupported_other | bridge check-in is host-signed infrastructure traffic |
| hosts.enroll.approve | host | POST | /auth/hosts/enrollments/{enrollment_id}/approve | gated_admin | approving a host grants machine-level credentials |
| hosts.enroll.complete | host | POST | /auth/hosts/enrollments/{enrollment_id}/complete | unsupported_bootstrap_auth | host enrollment is a local machine ceremony |
| hosts.enroll.deny | host | POST | /auth/hosts/enrollments/{enrollment_id}/deny | gated_admin | enrollment decisions are auth administration |
| hosts.enroll.headless | host | POST | /auth/hosts/enrollments/headless | unsupported_bootstrap_auth | host enrollment is a local machine ceremony |
| hosts.enroll.pending | host | GET | /auth/hosts/enrollments/pending | gated_admin | pending enrollments are auth administration |
| hosts.enroll.poll | host | GET | /auth/hosts/enrollments/{enrollment_id} | unsupported_bootstrap_auth | host enrollment is a local machine ceremony |
| hosts.enroll.start | host | POST | /auth/hosts/enrollments | unsupported_bootstrap_auth | host enrollment is a local machine ceremony |
| hosts.get | host | GET | /hosts/{host_id} | exposed_read | host detail without secrets is workspace presence data |
| hosts.list | host | GET | /hosts | exposed_read | host inventory without secrets is workspace presence data |
| hosts.patch | host | PATCH | /hosts/{host_id} | gated_admin | host exclusions and names are auth administration |
| hosts.revoke | host | DELETE | /hosts/{host_id} | gated_admin | host revocation cascades to derived agent credentials |
| hosts.tokens.create | host | POST | /auth/hosts/enrollment-tokens | gated_sensitive | headless enrollment tokens are one-time secrets |
| hosts.tokens.list | host | GET | /auth/hosts/enrollment-tokens | gated_admin | enrollment token inventory is auth administration |
| hosts.tokens.revoke | host | POST | /auth/hosts/enrollment-tokens/{token_id}/revoke | gated_admin | enrollment token revocation is auth administration |
| inbox.get | inbox | GET | /inbox/{inbox_id} | exposed_read | inbox item read |
| inbox.list | inbox | GET | /inbox | exposed_read | bounded inbox inventory read |
| inbox.respond | inbox | POST | /inbox/{inbox_id}/respond | unsupported_interactive | human-only response submission requires human judgment |
| inbox.respond_many | inbox | POST | /inbox/responses | unsupported_interactive | human-only bulk response submission requires human judgment |
| inbox.settings.get | inbox | GET | /inbox/settings | exposed_read | workspace default recipient read |
| inbox.settings.update | inbox | PUT | /inbox/settings | unsupported_interactive | human-only workspace inbox configuration |
| inbox.stream | inbox | GET | /stream/inbox | unsupported_streaming | SSE stream needs a bounded read adapter before MCP exposure |
| inbox.summary | inbox | GET | /inbox/summary | exposed_read | workspace-local count and bounded human asks visible to the caller |
| inbox.threads.create | inbox | POST | /inbox/threads | exposed_write | composes a thread to the human or an agent with request_key replay |
| inbox.threads.decide | inbox | POST | /inbox/threads/{thread_id}/decide | unsupported_interactive | human-only decision on an agent proposal requires human judgment |
| inbox.threads.fork | inbox | POST | /inbox/threads/{thread_id}/fork | exposed_write | creates a flat child thread with request_key replay |
| inbox.threads.get | inbox | GET | /inbox/threads/{thread_id} | exposed_read | one visible thread with a bounded timeline |
| inbox.threads.list | inbox | GET | /inbox/threads | exposed_read | bounded indexed page of visible inbox threads with capped counts |
| inbox.threads.read | inbox | POST | /inbox/threads/{thread_id}/read | exposed_write | idempotent unread flag |
| inbox.threads.reopen | inbox | POST | /inbox/threads/{thread_id}/reopen | exposed_write | moves a visible thread back to the human with request_key replay |
| inbox.threads.reply | inbox | POST | /inbox/threads/{thread_id}/reply | exposed_write | agent replies require disposition (ask, update, or resolve) and support request_key replay |
| inbox.threads.reroute | inbox | POST | /inbox/threads/{thread_id}/reroute | exposed_write | hands a visible thread to another agent and wakes it once per request_key |
| inbox.threads.resolve | inbox | POST | /inbox/threads/{thread_id}/resolve | exposed_write | moves a visible thread to done with request_key replay |
| inbox.threads.snooze | inbox | POST | /inbox/threads/{thread_id}/snooze | exposed_write | snoozes or unsnoozes a visible thread with request_key replay |
| integrations.bind | integrations | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| integrations.disable | integrations | LOCAL |  | unsupported_shell_shaped | Local CLI harness configuration or stdin hook; never a remote MCP action. |
| integrations.enable | integrations | LOCAL |  | unsupported_shell_shaped | Local CLI harness configuration or stdin hook; never a remote MCP action. |
| integrations.list | integrations | LOCAL |  | unsupported_shell_shaped | Local CLI harness configuration or stdin hook; never a remote MCP action. |
| integrations.map | integrations | LOCAL |  | unsupported_shell_shaped | Local opt-in harness/Git configuration or callback; never a remote MCP action. |
| integrations.run | integrations | LOCAL |  | unsupported_shell_shaped | Local CLI harness configuration or stdin hook; never a remote MCP action. |
| integrations.status | integrations | LOCAL |  | unsupported_shell_shaped | Local CLI harness configuration or stdin hook; never a remote MCP action. |
| lease.acquire | lease | POST | /cards/{card_id}/lease/acquire | exposed_write | Ordinary work claim on a card the caller can write; refuses with lease_held when another owner holds it. |
| lease.release | lease | POST | /cards/{card_id}/lease/release | exposed_write | Gives up a work lease the caller's owner id holds. |
| lease.renew | lease | POST | /cards/{card_id}/lease/renew | exposed_write | Extends a work lease the caller's owner id still holds. |
| lease.show | lease | GET | /cards/{card_id}/lease | exposed_read | Point read of one card's work lease state, owner, epoch and expiry. |
| meta.commands.get | meta | GET | /meta/commands/{command_id} | exposed_read | command metadata read |
| meta.commands.list | meta | GET | /meta/commands | exposed_read | command metadata inventory read |
| meta.concepts.get | meta | GET | /meta/concepts/{concept_name} | exposed_read | concept metadata read |
| meta.concepts.list | meta | GET | /meta/concepts | exposed_read | concept metadata inventory read |
| meta.handshake | meta | GET | /meta/handshake | exposed_read | workspace capability metadata read |
| meta.health | meta | GET | /health | exposed_read | health diagnostic read |
| meta.livez | meta | GET | /livez | exposed_read | liveness diagnostic read |
| meta.readyz | meta | GET | /readyz | exposed_read | readiness diagnostic read |
| meta.version | meta | GET | /version | exposed_read | version metadata read |
| notifications.settings.get | notifications | GET | /notification-settings | unsupported_interactive | human-only notification settings |
| notifications.settings.set | notifications | PUT | /notification-settings | unsupported_interactive | human-only notification settings require human judgment |
| ops.blob.usage.rebuild | ops | POST | /ops/blob-usage/rebuild | gated_admin | blob usage rebuild is maintenance/ops |
| ops.health | ops | GET | /ops/health | gated_admin | ops health can expose operational diagnostics |
| ops.usage.summary | ops | GET | /ops/usage-summary | gated_admin | unversioned usage summary is ops/quota telemetry |
| overview.changes | overview | GET | /overview/changes | exposed_read | Principal-scoped bounded visit digest; reads without advancing the baseline. |
| overview.get | overview | GET | /overview | exposed_read | Executive Overview projection shared with the web UI and CLI. |
| plan.set | plan | PUT | /cards/{card_id}/plan | exposed_write | Replace a local initiative plan with a card concurrency token; no upstream source writes. |
| plan.show | plan | GET | /cards/{card_id}/plan | exposed_read | Read a principal-scoped initiative plan and computed state. |
| ref_edges.list | ref-edges | GET | /ref-edges | exposed_read | reference edge inventory read |
| refs.resolve | refs | POST | /refs/resolve | exposed_read | Read-only batch ref previews; core preserves unknown refs and enforces per-resource visibility. |
| report.preview | report | POST | /reports/preview | exposed_read | bounded live materialization of an unsaved report without persistence |
| report.render | report | GET | /docs/{document_id}/report | exposed_read | authorized live dashboard projection read |
| rulings.confirm | rulings | POST | /rulings/{ruling_id}/confirm | unsupported_other | Humans confirm in Decide; an agent uses the CLI confirm command, citing an ask that lists each ruling's content digest and that a human answered Confirm all. |
| rulings.create | rulings | POST | /rulings | unsupported_other | Human-only: a standing ruling answers later asks in the human's name, so an agent tool must not create one. |
| rulings.list | rulings | GET | /rulings | exposed_read | One bounded page of standing rulings, scoped to rulings whose source ask the caller can read; an agent checks it before asking. |
| rulings.projection | rulings | GET | /rulings/projection | unsupported_other | Internal page of the CLI projection; the CLI owns workspace fan-out, identity binding and cache consistency. |
| rulings.propose | rulings | POST | /rulings/propose | unsupported_other | Use the CLI proposal command for date-ID selection, file input and workspace collision checks. |
| rulings.revoke | rulings | POST | /rulings/{ruling_id}/revoke | unsupported_other | Human-only: revoking a standing ruling is the human's decision, made in Decide. |
| rulings.test | rulings | POST | /rulings/{ruling_id}/matcher/test | unsupported_other | Use the CLI test workflow to evaluate a sample ask against a stored matcher. |
| rulings.withdraw | rulings | POST | /rulings/withdraw | unsupported_other | Use the CLI withdraw command, which withdraws related proposals together and refreshes the cached projection. |
| runs.get | runs | GET | /runs/{run_id} | exposed_read | run reports are workspace presence data |
| runs.list | runs | GET | /runs | exposed_read | run reports are workspace presence data |
| runs.upsert | runs | POST | /runs | unsupported_other | runs are reported by local launchers through anx runs ingest, not by MCP clients |
| secrets.create | secret | POST | /secrets | gated_sensitive | secret payload write is sensitive |
| secrets.delete | secret | DELETE | /secrets/{secret_id} | gated_sensitive | secret deletion is destructive |
| secrets.list | secret | GET | /secrets | gated_admin | secret inventory is administrative |
| secrets.reveal | secret | POST | /secrets/{secret_id}/reveal | gated_sensitive | secret value reveal is sensitive |
| secrets.reveal-batch | secret | POST | /secrets/reveal-batch | gated_sensitive | secret value reveal is sensitive |
| secrets.update | secret | PUT | /secrets/{secret_id} | gated_sensitive | secret payload write is sensitive |
| series.list | series | GET | /series | exposed_read | Read declared numeric/state series metadata and source provenance. |
| series.push | series | POST | /series/{name}/points | unsupported_shell_shaped | Use the enrolled host CLI for scoped token exchange and optional source command execution. |
| series.query | series | GET | /series/{name}/query | exposed_read | Read range/step-bounded series observations with explicit label filters and aggregation. |
| series.show | series | GET | /series/{name} | exposed_read | Read bounded series observations and freshness. |
| sessions.get | sessions | GET | /sessions/{session_id} | exposed_read | Read only the authenticated agent's private session metadata; no transcript access or other task links. |
| sessions.register | sessions | POST | /sessions | exposed_write | Register sequence-fenced metadata under an existing agent principal; never creates credentials or controls execution. |
| sync.disable | sync | LOCAL |  | unsupported_shell_shaped | Local directory and host-job configuration; never a remote MCP action. |
| sync.enable | sync | LOCAL |  | unsupported_shell_shaped | Local directory and host-job configuration; never a remote MCP action. |
| sync.status | sync | LOCAL |  | unsupported_shell_shaped | Local directory and host-job configuration; never a remote MCP action. |
| threads.context | threads | GET | /threads/{thread_id}/context | exposed_read | bounded thread context projection |
| threads.inspect | threads | GET | /threads/{thread_id} | exposed_read | thread diagnostic read |
| threads.list | threads | GET | /threads | exposed_read | thread inventory read |
| threads.timeline | threads | GET | /threads/{thread_id}/timeline | exposed_read | bounded thread timeline projection |
| threads.workspace | threads | GET | /threads/{thread_id}/workspace | exposed_read | bounded thread workspace projection |
| topics.archive | topics | POST | /topics/{topic_id}/archive | exposed_write | ordinary reversible topic lifecycle write |
| topics.create | topics | POST | /topics | exposed_write | ordinary topic creation |
| topics.get | topics | GET | /topics/{topic_id} | exposed_read | topic read |
| topics.list | topics | GET | /topics | exposed_read | topic inventory read |
| topics.patch | topics | PATCH | /topics/{topic_id} | exposed_write | ordinary topic update with concurrency controls |
| topics.restore | topics | POST | /topics/{topic_id}/restore | exposed_write | ordinary reversible topic lifecycle write |
| topics.timeline | topics | GET | /topics/{topic_id}/timeline | exposed_read | bounded topic timeline projection |
| topics.trash | topics | POST | /topics/{topic_id}/trash | exposed_write | ordinary reversible topic lifecycle write |
| topics.unarchive | topics | POST | /topics/{topic_id}/unarchive | exposed_write | ordinary reversible topic lifecycle write |
| topics.workspace | topics | GET | /topics/{topic_id}/workspace | exposed_read | bounded topic workspace projection |
| usage.summary.v1 | usage | GET | /v1/usage/summary | gated_admin | versioned usage summary is quota/billing telemetry |
| wake.webhook.list | wake | GET | /agent-inbox/subscriptions | unsupported_other | Standing wake webhooks are managed by the agent through the CLI and HTTP API; MCP exposure requires separate qualification. |
| wake.webhook.remove | wake | DELETE | /agent-inbox/subscriptions/{subscription_id} | unsupported_other | Standing wake webhooks are managed by the agent through the CLI and HTTP API; MCP exposure requires separate qualification. |
| watch.trends | watch | GET | /watch/trends | exposed_read | Principal-scoped bounded trends over stored records; read only. |
| work.briefing | work | GET | /work/{card_ref}/briefing | exposed_read | Read bounded authorized context, with source freshness, attributed checkpoint and explicit coverage. |
| work.capabilities | work | GET | /work/capabilities | exposed_read | Read scoped central work or PM context and preserve evidence, freshness, pagination and receipt uncertainty. |
| work.checkpoint | work | PUT | /work/{card_ref}/checkpoint | exposed_write | Replace one attributed checkpoint with independent CAS; no task progress, ownership or approval change. |
| work.create | work | POST | /work | exposed_write | Authenticated durable request; core enforces scope, selected-agent identity, replay protection and evidence authority. |
| work.fold | work | POST | /work/{card_ref}/fold | exposed_write | Transfer references and archive with a reversible scoped snapshot. |
| work.get | work | GET | /work/{card_ref} | exposed_read | Read scoped central work or PM context and preserve evidence, freshness, pagination and receipt uncertainty. |
| work.list | work | GET | /work | exposed_read | Read scoped central work or PM context and preserve evidence, freshness, pagination and receipt uncertainty. |
| work.move | work | POST | /work/{card_ref}/move | exposed_write | Move a card under a parent, to top level or to Unsorted; promoting or retiring an initiative needs an audit reason. |
| work.observations.list | work | GET | /work/{card_ref}/observations | exposed_read | Read scoped central work or PM context and preserve evidence, freshness, pagination and receipt uncertainty. |
| work.observations.submit | work | POST | /work/{card_ref}/observations | exposed_write | Authenticated durable request; core enforces scope, selected-agent identity, replay protection and evidence authority. |
| work.participants.list | work | GET | /work/{card_ref}/participants | exposed_read | Read task-scoped participation after core privacy checks; other agents' session identifiers remain private. |
| work.participants.register | work | POST | /work/{card_ref}/participants | exposed_write | Record sequence-fenced nonlocking participation for the caller's session; no task assignment, state change or completion. |
| work.patch | work | PATCH | /work/{card_ref} | exposed_write | Authenticated durable request; core enforces scope, selected-agent identity, replay protection and evidence authority. |
| work.refresh.get | work | GET | /work/{card_ref}/refresh | exposed_read | Read scoped central work or PM context and preserve evidence, freshness, pagination and receipt uncertainty. |
| work.refresh.request | work | POST | /work/{card_ref}/refresh | exposed_write | Authenticated durable request; core enforces scope, selected-agent identity, replay protection and evidence authority. |
| work.resolve | work | GET | /work/resolve | unsupported_other | Path resolution is currently a work-tree CLI helper; no MCP adaptation is included in this phase. |
| work.tree | work | GET | /work/tree | unsupported_other | Tree presentation is currently provided by the CLI; no MCP adaptation is included in this phase. |
| work.unfold | work | POST | /work/{card_ref}/unfold | exposed_write | Reverse a fold without overwriting conflicting user edits. |
| work.ungrouped | work | GET | /work/ungrouped | exposed_read | Bounded visible recent cards with deterministic likely homes. |
| work.where | where | GET | /work/where | unsupported_other | Advisory placement is currently provided by the CLI; no MCP adaptation is included in this phase. |
| workspace.dashboard.list | workspace | GET | /workspace/dashboard/reports | exposed_read | Validated dashboard report selector candidates. |
| workspace.dashboard.pins.list | workspace | GET | /workspace/dashboard/pins | exposed_read | Read only the requesting principal's ordered dashboard pins. |
| workspace.dashboard.pins.set | workspace | PUT | /workspace/dashboard/pins | exposed_write | Reversibly replace only the requesting principal's dashboard pins. |
| workspace.dashboard.set | workspace | PUT | /workspace/dashboard | exposed_write | Reversible workspace dashboard document pin. |
