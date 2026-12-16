# Agent Nexus command registry

Generated from `contracts/anx-openapi.yaml`.

- OpenAPI version: `3.1.0`
- Contract version: `0.6.0`
- Commands: `296`

## `access.index.status`

- CLI path: `access index status`
- HTTP: `GET /auth/access/index`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Check scan readiness and reader parity for a workspace.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `human_required`
- Output: Returns `PrivateAccessIndexStatus`.
- Agent notes: Use a human bearer session. Compare counters reset when core restarts.

## `actors.create`

- CLI path: `actors create`
- HTTP: `POST /actors`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Dev-only actor registration when dev_actor_mode is enabled.
- Concepts: `actors`, `auth`
- Error codes: `auth_required`, `invalid_request`, `dev_actor_mode_disabled`
- Output: Returns `{ actor }`.

## `actors.list`

- CLI path: `actors list`
- HTTP: `GET /actors`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Enumerate durable actor records for operator UI and dev fixtures.
- Concepts: `actors`, `auth`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ actors, next_cursor? }`.

## `adapters.declare`

- CLI path: `adapters declare`
- HTTP: `POST /adapters`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `file-and-body`
- Why: Declare an adapter and its series.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.
- Examples:
  - Declare before pushing: `anx adapters declare --body-file adapter.json`

## `adapters.delete`

- CLI path: `adapters delete`
- HTTP: `DELETE /adapters/{name}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Delete an adapter and its series.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.

## `adapters.list`

- CLI path: `adapters list`
- HTTP: `GET /adapters`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: List declared adapters.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.

## `adapters.revoke`

- CLI path: `adapters revoke`
- HTTP: `POST /adapters/{name}/revoke`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Revoke an adapter grant.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.

## `adapters.token`

- CLI path: `adapters token`
- HTTP: `POST /adapters/{name}/token`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Exchange owner identity for a scoped series-write token.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.

## `agent.handoffs.ack`

- CLI path: `agent handoffs ack`
- HTTP: `POST /agent-handoffs/{handoff_id}/ack`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Attest that the recipient checked every reference, or record the first inaccessible reference.
- Concepts: `agents`
- Error codes: `agent_required`, `invalid_request`, `not_found`, `conflict`, `ref_unavailable`
- Output: Returns the current handoff receipt.
- Agent notes: Use the authorized source tooling for each ref. Only the intended recipient can acknowledge pickup.

## `agent.handoffs.get`

- CLI path: `agent handoffs get`
- HTTP: `GET /agent-handoffs/{handoff_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Read transport delivery and recipient pickup independently.
- Concepts: `agents`
- Error codes: `agent_required`, `not_found`
- Output: Returns the current handoff receipt.
- Agent notes: Only the sender and recipient can read a receipt. Delivery and pickup do not change task state.

## `agent.handoffs.send`

- CLI path: `agent handoffs send`
- HTTP: `POST /agent-handoffs`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Address a workspace agent by actor identity with portable references.
- Concepts: `agents`
- Error codes: `agent_required`, `invalid_request`, `not_found`, `ref_unavailable`
- Output: Returns the current handoff receipt.
- Agent notes: Use a registered workspace actor ID and an explicit deadline within seven days. Canonical refs are event:<id>, multica:issue:<uuid>, and GitHub issue, pull request or full commit URLs. Replay the same refs, recipient and deadline for the original record.

## `agent.inbox.answers.read`

- CLI path: `agent inbox answers read`
- HTTP: `POST /agent-inbox/answers/read`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Persist answer-level read state independently from a wake notification batch.
- Concepts: `agents`, `inbox`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ answer }` with the per-answer read state.
- Agent notes: Only the requesting agent can mark one of its own response events read. This state is independent from wake notification read state.

## `agent.inbox.asks.list`

- CLI path: `agent inbox asks list`
- HTTP: `GET /agent-inbox/asks`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Requester-scoped projection of open and answered asks, including per-answer read state.
- Concepts: `agents`, `inbox`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ items, page_info }` with keyset pagination.
- Agent notes: Results are scoped to the authenticated requester and keyset-paginated; do not infer open state from a partial event timeline. Open asks carry human_replies and latest_human_reply when a human replied on the thread after filing; use anx reply on inbox_thread_ref with exactly one of --ask, --update or --resolve.

## `agent.inbox.subscribe`

- CLI path: `agent inbox subscribe`
- HTTP: `POST /agent-inbox/subscriptions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Subscribe to future asks by the authenticated agent.
- Concepts: `inbox`, `write`
- Error codes: `not_found`, `auth_required`, `invalid_request`, `quota_exceeded`
- Output: Returns subscription or receipt.
- Agent notes: Requester-only subscription; webhook secrets are returned once and encrypted at rest. Labels must not contain secrets.

## `agent.notification-receipts.stream`

- HTTP: `GET /stream/agent-notification-receipts`
- Stability: `beta`
- Surface: `projection`
- Input mode: `query`
- Why: Server-sent events feed of sender/operator-visible agent wake receipt updates for a backing thread.
- Concepts: `agents`, `notifications`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: SSE `notification_receipt` events with JSON payloads `{ "receipt": <AgentNotificationReceipt> }`.

## `agent.notifications.dismiss`

- CLI path: `agent notifications dismiss`
- HTTP: `POST /agent-notifications/dismiss`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Dismiss a wake notification for the authenticated agent.
- Concepts: `agents`, `notifications`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ event, notification }`.

## `agent.notifications.list`

- CLI path: `agent notifications list`
- HTTP: `GET /agent-notifications`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Derived read of notifications for the authenticated agent.
- Concepts: `agents`, `notifications`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ items, generated_at }`.

## `agent.notifications.read`

- CLI path: `agent notifications read`
- HTTP: `POST /agent-notifications/read`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Record read state for a wake notification.
- Concepts: `agents`, `notifications`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ event, notification }`.

## `agent.wakeups.stream`

- CLI path: `agent wakeups stream`
- HTTP: `GET /stream/agent-wakeups`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Consume bounded positions from the existing wake update log for the authenticated agent.
- Concepts: `inbox`
- Error codes: `not_found`, `auth_required`
- Output: SSE notification_receipt contains the authorized wake.
- Agent notes: Current resource access applies on every poll.

## `agents.get`

- CLI path: `agents get`
- HTTP: `GET /agents/{agent_id}`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Inspect one agent's state and recent activity.
- Concepts: `agents`, `runs`, `cards`, `inbox`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ agent, recent_cards, recent_runs, open_asks, recent_notes }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `agents.list`

- CLI path: `agents list`
- HTTP: `GET /agents`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: See who is working or waiting.
- Concepts: `agents`, `runs`, `inbox`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ agents }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `agents.me.get`

- CLI path: `agents me`
- HTTP: `GET /agents/me`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Resolve any workspace bearer to its principal and durable actor identity, including host-derived agent details when present.
- Concepts: `auth`, `agents`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ agent: PrincipalSelf }` for a human, derived/adopted agent, or standalone agent.

## `agents.me.presence`

- CLI path: `work presence`
- HTTP: `PATCH /agents/me/presence`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Report current card and progress.
- Concepts: `agents`, `cards`, `runs`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `run_attribution_invalid`
- Output: Returns `{ presence }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `agents.stream`

- CLI path: `agents stream`
- HTTP: `GET /stream/agents`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Prompt clients to refresh the agent roster without writing presence telemetry to workspace events.
- Concepts: `agents`
- Error codes: `auth_required`, `invalid_token`
- Output: SSE `agents_changed` messages with JSON `{ "revision": <integer> }`; no agent data or event-log cursor.
- Agent notes: This is an ephemeral invalidation stream. Refetch the roster on connect, notification, and reconnect; do not treat revisions as durable event IDs.

## `artifacts.archive`

- CLI path: `artifacts archive`
- HTTP: `POST /artifacts/{artifact_id}/archive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Set archived_at on artifact metadata (orthogonal to trash lifecycle).
- Concepts: `artifacts`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ artifact }`.

## `artifacts.attachments.create`

- CLI path: `artifacts attachments create`
- HTTP: `POST /artifacts/attachments`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `multipart-form`
- Why: Create kind=attachment via multipart form (efficient binary upload; previews use GET /artifacts/{artifact_id}/content, where the path segment accepts artifact ref or handle).
- Concepts: `artifacts`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `conflict`, `unsupported_mime`, `payload_too_large`, `quota_exceeded`
- Output: Returns `{ artifact }`.
- Agent notes: Optional request_key atomically binds metadata, original filename, MIME and file bytes to an actor-scoped original-result replay. Changed key reuse returns 409; fresh authorization applies. Multipart/form-data upload; generated HTTP Invoke helpers JSON-encode bodies and are not suitable—use UI, curl -F, or a multipart-aware client.

## `artifacts.content`

- CLI path: `artifacts content`
- HTTP: `GET /artifacts/{artifact_id}/content`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Return raw artifact bytes with accurate Content-Type, Content-Disposition, ETag, and Last-Modified for attachments.
- Concepts: `artifacts`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Raw bytes or JSON/text depending on artifact.

## `artifacts.create`

- CLI path: `artifacts create`
- HTTP: `POST /artifacts`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Store content-addressed artifact metadata and payload (bytes, text, or structured JSON).
- Concepts: `artifacts`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `conflict`, `quota_exceeded`
- Output: Returns `{ artifact }`.

## `artifacts.get`

- CLI path: `artifacts get`
- HTTP: `GET /artifacts/{artifact_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve immutable artifact metadata referenced from timelines and resources.
- Concepts: `artifacts`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ artifact }`.

## `artifacts.list`

- CLI path: `artifacts list`
- HTTP: `GET /artifacts`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Search and filter immutable artifacts across the workspace.
- Concepts: `artifacts`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ artifacts }`.

## `artifacts.purge`

- CLI path: `artifacts purge`
- HTTP: `POST /artifacts/{artifact_id}/purge`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Permanently delete a trashed artifact (human-gated).
- Concepts: `artifacts`, `write`
- Error codes: `auth_required`, `human_only`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ purged, artifact_ref, artifact_handle }`; internal artifact_id may appear for admin/debug compatibility.

## `artifacts.restore`

- CLI path: `artifacts restore`
- HTTP: `POST /artifacts/{artifact_id}/restore`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear trash lifecycle fields on an artifact after an explicit restore action.
- Concepts: `artifacts`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ artifact }`.

## `artifacts.trash`

- CLI path: `artifacts trash`
- HTTP: `POST /artifacts/{artifact_id}/trash`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Move artifact metadata to trash with an explicit operator reason.
- Concepts: `artifacts`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `quota_exceeded`
- Output: Returns `{ artifact }`.

## `artifacts.unarchive`

- CLI path: `artifacts unarchive`
- HTTP: `POST /artifacts/{artifact_id}/unarchive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear archived_at on artifact metadata.
- Concepts: `artifacts`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ artifact }`.

## `asks.batch.create`

- CLI path: `ask batch`
- HTTP: `POST /asks/batch`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Let an agent file N related asks that a human answers in one pass.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `conflict`, `quota_exceeded`, `review_link_required`, `ask_lint_failed`
- Output: Returns `{ batch_id, events, ask_lint }`.
- Agent notes: Cost is bounded by the batch size (hard cap 10). Each ask passes the same validation as POST /events for human_attention_requested, including requester identity, title rules, markdown hygiene and reference conventions. A review link in shared context covers all members.

## `asks.delivery`

- CLI path: `asks delivery`
- HTTP: `POST /asks/{ask_id}/delivery`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Record a local delivery receipt.
- Concepts: `inbox`, `write`
- Error codes: `not_found`, `auth_required`, `invalid_request`, `quota_exceeded`
- Output: Returns subscription or receipt.
- Agent notes: Requester-only subscription; webhook secrets are returned once and encrypted at rest. Labels must not contain secrets.

## `asks.get`

- CLI path: `asks get`
- HTTP: `GET /asks/{ask_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Read one ask and its task outcome without recomputing Inbox projections.
- Concepts: `inbox`
- Error codes: `not_found`, `auth_required`
- Output: Returns AskOutcome.
- Agent notes: Current resource access applies on every read.

## `asks.lint`

- CLI path: `ask lint`
- HTTP: `POST /ask-lint`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Check an ask without filing it.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns AskLintEnvelope.
- Agent notes: Returns findings without filing or recording a match.

## `asks.policy.confirm`

- CLI path: `policy confirm`
- HTTP: `POST /ask-policy/{version}/confirm`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Confirm a proposed ask policy.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns AskPolicyVersion.
- Agent notes: Relaxing proposals require direct human confirmation.

## `asks.policy.edit`

- CLI path: `policy edit`
- HTTP: `PUT /ask-policy`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Replace the workspace ask policy as a human.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns AskPolicyVersion.
- Agent notes: Use the current active version as base_version.

## `asks.policy.history`

- CLI path: `policy history`
- HTTP: `GET /ask-policy/versions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Read ask policy version history.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns AskPolicyHistory.
- Agent notes: Pass next_before to continue paging.

## `asks.policy.propose`

- CLI path: `policy propose`
- HTTP: `POST /ask-policy/propose`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Propose a policy merge patch for human review.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns AskPolicyVersion.
- Agent notes: Include readable event evidence and reuse the key on retry.

## `asks.policy.reject`

- CLI path: `policy reject`
- HTTP: `POST /ask-policy/{version}/reject`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Reject a proposed ask policy.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns AskPolicyVersion.
- Agent notes: A human can reject a pending proposal.

## `asks.policy.show`

- CLI path: `policy show`
- HTTP: `GET /ask-policy`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Read the workspace ask policy.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns AskPolicyResponse.
- Agent notes: Version zero uses the built-in policy.

## `asks.presentation.get`

- CLI path: `ask presentation`
- HTTP: `GET /asks/{ask_id}/presentation`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Improve clarity while preserving answer integrity.
- Concepts: `inbox`, `read`
- Error codes: `auth_required`, `not_found`
- Output: Returns AskPresentationState.
- Agent notes: Read presentation_revision before revising. Preserve request_key across retries.

## `asks.resolve`

- CLI path: `ask resolve`
- HTTP: `POST /asks/{ask_id}/resolve`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Answer an ask under a ruling.
- Concepts: `asks`
- Error codes: `auth_required`, `grant_required`, `invalid_request`, `not_found`, `conflict`
- Output: Returns the updated ask metadata or the answer event.
- Agent notes: Core checks the grant and current ask in the write transaction.

## `asks.retire`

- CLI path: `ask retire`
- HTTP: `POST /asks/{ask_id}/retire`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Remove stale asks reversibly without fabricating a human decision.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `forbidden`, `not_found`, `invalid_request`, `conflict`
- Output: Returns AskRetirementResult.
- Agent notes: Supply reason and evidence to retire. Undo uses if_retirement from anx await or the retirement result. Preserve request_key after an uncertain result.

## `asks.retire_by_subject_key`

- HTTP: `POST /asks/retire`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Close stale asks about an externally settled subject in one idempotent call.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `forbidden`, `invalid_request`, `conflict`
- Output: Returns AskSubjectKeyRetirementResult.
- Agent notes: CLI is anx ask retire --subject-key KEY --reason TEXT --evidence REF. Preserve request_key after an uncertain result.

## `asks.revise`

- CLI path: `ask revise`
- HTTP: `POST /asks/{ask_id}/revise`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Improve clarity while preserving answer integrity.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `forbidden`, `not_found`, `invalid_request`, `conflict`
- Output: Returns AskPresentationState.
- Agent notes: Read presentation_revision before revising. Preserve request_key across retries.

## `asks.stream`

- CLI path: `asks stream`
- HTTP: `GET /stream/asks/{ask_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Await one ask with indexed point reads and no projection recomputation.
- Concepts: `inbox`
- Error codes: `not_found`, `auth_required`
- Output: SSE outcome contains AskOutcome; stream ends on terminal state. While the ask is open, each new human reply on its inbox thread is also sent as a followup event carrying AskHumanReply plus ask_id and inbox_thread_ref; replies already in the first outcome are not repeated.
- Agent notes: Current resource access applies on every poll.

## `asks.subscribe`

- CLI path: `asks subscribe`
- HTTP: `POST /asks/{ask_id}/subscriptions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Subscribe to one ask.
- Concepts: `inbox`, `write`
- Error codes: `not_found`, `auth_required`, `invalid_request`, `quota_exceeded`
- Output: Returns subscription or receipt.
- Agent notes: Requester-only subscription; webhook secrets are returned once and encrypted at rest. Labels must not contain secrets.

## `asks.triage`

- CLI path: `ask triage`
- HTTP: `POST /asks/{ask_id}/triage`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Triage an ask.
- Concepts: `asks`
- Error codes: `auth_required`, `grant_required`, `invalid_request`, `not_found`, `conflict`
- Output: Returns the updated ask metadata or the answer event.
- Agent notes: Core checks the grant and current ask in the write transaction.

## `attention.changes`

- CLI path: `attention changes`
- HTTP: `GET /attention/changes`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read dashboard changes without moving its visit marker
- Concepts: `attention`, `cards`
- Error codes: `auth_required`, `forbidden`, `invalid_request`, `not_found`, `conflict`
- Output: Returns workspace-local attention records.
- Agent notes: Pure records and deterministic rules. Reads never advance human visits.

## `attention.visits`

- CLI path: `attention visits`
- HTTP: `POST /attention/visits`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Record the authenticated principal dashboard visit
- Concepts: `attention`, `cards`
- Error codes: `auth_required`, `forbidden`, `invalid_request`, `not_found`, `conflict`
- Output: Returns workspace-local attention records.
- Agent notes: Pure records and deterministic rules. Reads never advance human visits.

## `auth.access-requests.approve`

- CLI path: `auth access-requests approve`
- HTTP: `POST /auth/access-requests/{request_id}/approve`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Request and review explicit workspace authority.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `agent_revoked`, `human_required`, `invalid_json`, `invalid_request`, `request_too_large`, `not_found`, `conflict`, `access_request_expired`, `adapter_admin_refused`, `agent_archived`, `quota_exceeded`, `primitives_unavailable`
- Output: Returns `AccessRequestResponse`.
- Agent notes: Agents request their own grant. Humans alone decide requests and read the Access queue.

## `auth.access-requests.deny`

- CLI path: `auth access-requests deny`
- HTTP: `POST /auth/access-requests/{request_id}/deny`
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Request and review explicit workspace authority.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `agent_revoked`, `agent_archived`, `human_required`, `invalid_json`, `invalid_request`, `request_too_large`, `not_found`, `conflict`, `access_request_expired`, `quota_exceeded`, `primitives_unavailable`
- Output: Returns `AccessRequestResponse`.
- Agent notes: Agents request their own grant. Humans alone decide requests and read the Access queue.

## `auth.access-requests.list`

- CLI path: `auth access-requests list`
- HTTP: `GET /auth/access-requests`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Request and review explicit workspace authority.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `agent_required`, `human_required`, `invalid_request`, `not_found`, `conflict`
- Output: Returns `AccessRequestsResponse`.
- Agent notes: Agents request their own grant. Humans alone decide requests and read the Access queue.

## `auth.access-requests.request`

- CLI path: `auth access-requests request`
- HTTP: `POST /auth/access-requests`
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Request and review explicit workspace authority.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `agent_required`, `human_required`, `invalid_request`, `adapter_admin_refused`, `already_granted`, `not_found`, `conflict`
- Output: Returns `AccessRequestResponse`.
- Agent notes: Agents request their own grants and await access-request:<id> on the existing ask stream (approved exits 0, denied 9, expired 12). Humans alone decide requests and read the Access queue. Another agent cannot read the request.

## `auth.access-requests.summary`

- CLI path: `auth access-requests summary`
- HTTP: `GET /auth/access/summary`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Request and review explicit workspace authority.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `agent_required`, `human_required`, `invalid_request`, `not_found`, `conflict`
- Output: Returns `AccessSummary`.
- Agent notes: Agents request their own grant. Humans alone decide requests and read the Access queue.

## `auth.admins.grant`

- CLI path: `auth admins grant`
- HTTP: `POST /auth/admins/{principal_id}/grant`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Manage explicit workspace administration authority for agents.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `human_required`, `invalid_request`, `adapter_admin_refused`, `agent_archived`, `not_found`
- Output: Returns `AuthAdminResponse`.
- Agent notes: Only a human can change a grant. No default grant is assigned to agents or hosts.

## `auth.admins.list`

- CLI path: `auth admins list`
- HTTP: `GET /auth/admins`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Manage explicit workspace administration authority for agents.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `invalid_request`
- Output: Returns `AuthAdminsResponse`.
- Agent notes: Only a human can change a grant. No default grant is assigned to agents or hosts.

## `auth.admins.revoke`

- CLI path: `auth admins revoke`
- HTTP: `POST /auth/admins/{principal_id}/revoke`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Manage explicit workspace administration authority for agents.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`, `human_required`, `invalid_request`, `not_found`
- Output: Returns `AuthAdminResponse`.
- Agent notes: Only a human can change a grant. No default grant is assigned to agents or hosts.

## `auth.audit.list`

- CLI path: `auth audit list`
- HTTP: `GET /auth/audit`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Operator audit trail for auth-sensitive actions.
- Concepts: `auth`, `audit`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns audit list JSON.

## `auth.bootstrap.status`

- CLI path: `auth bootstrap status`
- HTTP: `GET /auth/bootstrap/status`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Report whether first-human passkey bootstrap registration is still available; hosts cannot bootstrap.
- Concepts: `auth`
- Output: Returns `{ bootstrap_registration_available, dev_passkey_bypass_available? }`, where the dev bypass field reflects the effective local-only passkey bypass capability.

## `auth.grants.set`

- CLI path: `auth grants set`
- HTTP: `PUT /auth/principals/{principal_id}/grants`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Change which structural actions an agent is allowed to take.
- Concepts: `auth`
- Error codes: `auth_required`, `human_required`, `invalid_request`, `adapter_admin_refused`, `agent_archived`, `not_found`, `conflict`, `grants_conflict`
- Output: Returns the agent principal ID, its grants and the grants it held before.
- Agent notes: Only a human can change agent permissions.

## `auth.invites.create`

- CLI path: `auth invites create`
- HTTP: `POST /auth/invites`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Issue a one-time invite for a human principal; kind must be human.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `human_required`
- Output: Returns `{ invite, token }`.

## `auth.invites.list`

- CLI path: `auth invites list`
- HTTP: `GET /auth/invites`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Operator listing of outstanding invites.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ invites }`.

## `auth.invites.revoke`

- CLI path: `auth invites revoke`
- HTTP: `POST /auth/invites/{invite_id}/revoke`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Invalidate an outstanding invite by id.
- Concepts: `auth`
- Error codes: `human_required`, `auth_required`, `invalid_request`, `not_found`, `invalid_token`
- Output: Returns `{ invite }`.

## `auth.passkey.dev.login`

- CLI path: `auth passkey dev login`
- HTTP: `POST /auth/passkey/dev/login`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Local development bypass when ANX_ALLOW_PASSKEY_DEV_BYPASS=1 and the workspace carries the local-only .anx-dev-insecure-auth marker; optional username or display_name, or sole passkey principal.
- Concepts: `auth`, `passkeys`
- Error codes: `invalid_request`, `not_found`, `dev_passkey_bypass_disabled`
- Output: Returns `{ agent, tokens }`.

## `auth.passkey.dev.register`

- CLI path: `auth passkey dev register`
- HTTP: `POST /auth/passkey/dev/register`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Local development bypass for human onboarding when ANX_ALLOW_PASSKEY_DEV_BYPASS=1 and the workspace carries the local-only .anx-dev-insecure-auth marker; stores a synthetic credential. Optional existing_actor_id links a pre-seeded actor when ANX_DEV_REGISTER_LINKED_ACTORS=1.
- Concepts: `auth`, `passkeys`
- Error codes: `invalid_request`, `invalid_token`, `dev_passkey_bypass_disabled`
- Output: Returns `{ agent, tokens }`.

## `auth.passkey.login.options`

- CLI path: `auth passkey login options`
- HTTP: `POST /auth/passkey/login/options`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: WebAuthn assertion challenge for returning principals.
- Concepts: `auth`, `passkeys`
- Error codes: `invalid_request`, `human_required`
- Output: Returns `{ session_id, options }`.

## `auth.passkey.login.verify`

- CLI path: `auth passkey login verify`
- HTTP: `POST /auth/passkey/login/verify`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Verify WebAuthn assertion and issue tokens.
- Concepts: `auth`, `passkeys`
- Error codes: `invalid_request`, `invalid_token`, `human_required`
- Output: Returns `{ agent, tokens }`.

## `auth.passkey.register.options`

- CLI path: `auth passkey register options`
- HTTP: `POST /auth/passkey/register/options`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: WebAuthn registration challenge for workspace humans.
- Concepts: `auth`, `passkeys`
- Error codes: `invalid_request`, `human_required`
- Output: Returns `{ session_id, options }`.

## `auth.passkey.register.verify`

- CLI path: `auth passkey register verify`
- HTTP: `POST /auth/passkey/register/verify`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Verify WebAuthn attestation and issue tokens.
- Concepts: `auth`, `passkeys`
- Error codes: `invalid_request`, `invalid_token`, `human_required`
- Output: Returns `{ agent, tokens }` for a human passkey principal.

## `auth.principals.list`

- CLI path: `auth principals list`
- HTTP: `GET /auth/principals`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Operator visibility into registered principals for the workspace.
- Concepts: `auth`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns principal list JSON.

## `auth.principals.revoke`

- CLI path: `auth principals revoke`
- HTTP: `POST /auth/principals/{principal_id}/revoke`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Administrative revocation of a principal linkage.
- Concepts: `auth`
- Error codes: `human_required`, `auth_required`, `invalid_request`, `not_found`, `invalid_token`, `conflict`
- Output: Returns result JSON.

## `auth.token`

- CLI path: `auth token`
- HTTP: `POST /auth/token`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Assertion or refresh-token exchange for bearer access.
- Concepts: `auth`
- Error codes: `invalid_request`, `invalid_token`, `key_mismatch`, `host_revoked`, `agent_excluded`, `agent_archived`, `agent_handle_taken`, `agent_revoked`, `persona_unknown`, `rate_limited`, `auth_unavailable`, `busy`
- Output: Host assertion returns `{ agent, tokens: { access_token, token_type, expires_in } }`; other grants retain their existing `{ tokens }` envelope.

## `boards.archive`

- CLI path: `boards archive`
- HTTP: `POST /boards/{board_id}/archive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Soft-archive a board and derive its lifecycle state from archived_at.
- Concepts: `boards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board }`.

## `boards.cards.batch_add`

- CLI path: `boards cards create-batch`
- HTTP: `POST /boards/{board_id}/cards/batch`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Create multiple cards in one transaction using a single board concurrency token.
- Concepts: `boards`, `cards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board, cards }`.

## `boards.cards.get`

- CLI path: `boards cards get`
- HTTP: `GET /boards/{board_id}/cards/{card_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve a card through its board membership context.
- Concepts: `boards`, `cards`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ card }`.

## `boards.cards.list`

- CLI path: `boards cards list`
- HTTP: `GET /boards/{board_id}/cards`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: List cards on one board in canonical order.
- Concepts: `boards`, `cards`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ board_ref, board_handle, cards }`; internal board_id may appear for admin/debug compatibility.

## `boards.create`

- CLI path: `boards create`
- HTTP: `POST /boards`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Create a durable board over topics and cards.
- Concepts: `boards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `quota_exceeded`
- Output: Returns `{ board }`.

## `boards.get`

- CLI path: `boards get`
- HTTP: `GET /boards/{board_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve canonical board state and summary.
- Concepts: `boards`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ board, summary }`.

## `boards.list`

- CLI path: `boards list`
- HTTP: `GET /boards`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Scan durable coordination boards and lightweight summaries.
- Concepts: `boards`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ boards, next_cursor? }` (each `boards[]` item is `{ board, summary }` with `summary` a `BoardSummary` projection, not the board's text blurb).

## `boards.patch`

- CLI path: `boards patch`
- HTTP: `PATCH /boards/{board_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Update board metadata with optimistic concurrency.
- Concepts: `boards`, `write`, `concurrency`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board }`.

## `boards.purge`

- CLI path: `boards purge`
- HTTP: `POST /boards/{board_id}/purge`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Permanently delete a trashed board (human-gated).
- Concepts: `boards`, `write`
- Error codes: `auth_required`, `human_only`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ purged, board_ref, board_handle }`; internal board_id may appear for admin/debug compatibility.

## `boards.restore`

- CLI path: `boards restore`
- HTTP: `POST /boards/{board_id}/restore`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear trash lifecycle fields on a board after an explicit restore action.
- Concepts: `boards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board }`.

## `boards.trash`

- CLI path: `boards trash`
- HTTP: `POST /boards/{board_id}/trash`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Move board to trash with an explicit operator reason.
- Concepts: `boards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board }`.

## `boards.unarchive`

- CLI path: `boards unarchive`
- HTTP: `POST /boards/{board_id}/unarchive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear archived_at on a board (restore default list visibility).
- Concepts: `boards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board }`.

## `boards.workspace`

- CLI path: `boards workspace`
- HTTP: `GET /boards/{board_id}/workspace`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Load the operator-facing board workspace with cards, docs, and inbox sections.
- Concepts: `boards`, `workspace`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ board, primary_topic, cards, documents, inbox, board_summary, projection_freshness, board_summary_freshness, warnings, section_kinds, generated_at }`.

## `bridge.add`

- CLI path: `bridge add`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Pins enrolled workspace/host/actor identity, keeps existing resume roots, and explicitly enables independent jobs.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `identity_changed`, `migration_blocked`
- Output: CLI envelope v2.
- Agent notes: Pins enrolled workspace/host/actor identity, keeps existing resume roots, and explicitly enables independent jobs.
- Examples:
  - Operate the opt-in host bridge.: `anx bridge add`

## `bridge.doctor`

- CLI path: `bridge doctor`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Checks host readiness, retained namespaces, migration state and elected Git writers.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `identity_changed`, `migration_blocked`
- Output: CLI envelope v2.
- Agent notes: Checks host readiness, retained namespaces, migration state and elected Git writers.
- Examples:
  - Operate the opt-in host bridge.: `anx bridge doctor`

## `bridge.install`

- CLI path: `bridge install`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Single host unit with ownership-verified migration; preview first. Never silently drops registrations.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `identity_changed`, `migration_blocked`
- Output: CLI envelope v2.
- Agent notes: Single host unit with ownership-verified migration; preview first. Never silently drops registrations.
- Examples:
  - Operate the opt-in host bridge.: `anx bridge install`

## `bridge.reconcile`

- CLI path: `bridge reconcile`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Inspects and settles wake runtime receipts left executing or uncertain after an interrupted run, so a registration can become ready again.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `receipt_unreadable`
- Output: CLI envelope v2.
- Agent notes: Local only. Previews without --yes. --yes needs an explicit --outcome and --as, --workspace, --wakeup-id or --all; completed or failed reports the verified outcome on the wake's next delivery, discard fences it locally. Refuses while the recorded runtime process group or bridge still runs unless --force after confirming it is idle; never re-runs a wake.
- Examples:
  - Preview stuck wake receipts for one agent.: `anx bridge reconcile --as worker --dry-run`
  - Discard every stuck wake receipt on this host.: `anx bridge reconcile --all --yes --outcome discard`
  - Settle a verified failed wake.: `anx bridge reconcile --as worker --workspace example --yes --outcome failed`

## `bridge.remove`

- CLI path: `bridge remove`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Removes a local agent registration without deleting retained commands or receipts; works after revocation.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`
- Output: CLI envelope v2.
- Agent notes: Stops that registration on the next supervisor tick. Interrupted outcomes remain inspectable; no records are deleted.
- Examples:
  - Retire an agent from the host bridge.: `anx bridge remove --as worker --workspace example`

## `bridge.run`

- CLI path: `bridge run`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Single host supervisor; no per-agent flags. All jobs and signed presence are explicit opt-in.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `identity_changed`, `migration_blocked`
- Output: CLI envelope v2.
- Agent notes: Single host supervisor; no per-agent flags. All jobs and signed presence are explicit opt-in.
- Examples:
  - Operate the opt-in host bridge.: `anx bridge run`

## `bridge.start`

- CLI path: `bridge start`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Starts only the canonical host service.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `identity_changed`, `migration_blocked`
- Output: CLI envelope v2.
- Agent notes: Starts only the canonical host service.
- Examples:
  - Operate the opt-in host bridge.: `anx bridge start`

## `bridge.status`

- CLI path: `bridge status`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Local host service and registration status.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `identity_changed`, `migration_blocked`
- Output: CLI envelope v2.
- Agent notes: Local host service and registration status.
- Examples:
  - Operate the opt-in host bridge.: `anx bridge status`

## `bridge.stop`

- CLI path: `bridge stop`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Stops only the canonical host service; interrupted callback outcomes require reconciliation.
- Concepts: `hosts`, `integrations`
- Error codes: `invalid_args`, `invalid_flags`, `identity_changed`, `migration_blocked`
- Output: CLI envelope v2.
- Agent notes: Stops only the canonical host service; interrupted callback outcomes require reconciliation.
- Examples:
  - Operate the opt-in host bridge.: `anx bridge stop`

## `brief.decisions.get`

- HTTP: `GET /brief/decisions/{ask_id}`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: A permalink must open an ask the brief cap left out, and must not call a still-open ask closed.
- Concepts: `home`, `inbox`
- Error codes: `auth_required`, `invalid_token`, `not_found`, `not_open`, `brief_unavailable`
- Output: Returns `{ decision }` using the brief.v1 decision shape. 409 not_open and 404 not_found have no decision.
- Agent notes: Point read. ask_id seeks brief_asks by primary key; an inbox item id seeks idx_brief_asks_inbox_item. The event and thread join by primary key. A batch loads at most 10 open siblings through idx_brief_asks_batch. No workspace scan.

## `brief.decisions.list`

- HTTP: `GET /brief/decisions`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: An open ask past the 50-item brief cap must stay reachable from Decide.
- Concepts: `home`, `inbox`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `brief_unavailable`
- Output: Returns `{ decisions, total, next_cursor? }`. next_cursor is omitted on the last page.
- Agent notes: One equality seek per reader identity on idx_attention_asks_recipient (recipient, state), then a sort of that reader's open asks and LIMIT 50. COUNT uses the same index. Events and threads join by primary key. The page and the count are the reader's open asks, not the workspace. GET /brief is unchanged.

## `brief.get`

- CLI path: `orient`
- HTTP: `GET /brief`
- Stability: `stable`
- Surface: `projection`
- Input mode: `none`
- Why: One brief for the human surfaces and the agent orient loop.
- Concepts: `home`, `inbox`, `cards`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: HTTP returns bare brief.v1. rollup=summary compacts each initiatives[] and loops[] rollup (counts kept; at most 10 children, past_promise then needs_viewer then existing order, nested rollup null, workstreams []); full is the default. CLI orient --json requests rollup=summary unless --full and preserves the response verbatim in result, plus a separate top-level workspace field (alias, base_url, source, other_aliases). Text mode omits rollup.
- Agent notes: Principal-scoped passive read. Bounded per request — materialized facts, indexed lookups and at most 50 rows per section; durations are computed at read time. Counts and refs are filtered by the caller's access.

## `cards.archive`

- CLI path: `cards archive`
- HTTP: `POST /cards/{card_id}/archive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Soft-delete a first-class card by setting archived_at (board concurrency via if_board_updated_at).
- Concepts: `cards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `already_trashed`, `quota_exceeded`
- Output: Returns `{ board, card }`.

## `cards.create`

- CLI path: `cards create`
- HTTP: `POST /cards`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Create a card by supplying board_ref or board_handle in the request body. Use this canonical card workflow path for single-card creation.
- Concepts: `cards`, `boards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board, card }`.

## `cards.get`

- CLI path: `cards get`
- HTTP: `GET /cards/{card_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve one first-class card by public ref or handle.
- Concepts: `cards`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ card }`.

## `cards.list`

- CLI path: `cards list`
- HTTP: `GET /cards`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Scan the canonical card store. `cards.*` is the store API; `work.*` is the operator Tasks projection over the same rows. Use this family for card workflow writes.
- Concepts: `cards`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ cards }`.

## `cards.move`

- CLI path: `cards move`
- HTTP: `POST /cards/{card_id}/move`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Move a card between columns or boards using its first-class identity. board_ref changes primary membership; omission preserves it. The source board token and optional work version fence the atomic move and audit.
- Concepts: `cards`, `boards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `outcome_unknown`, `busy`, `quota_exceeded`
- Output: Returns `{ card }`.

## `cards.patch`

- CLI path: `cards patch`
- HTTP: `PATCH /cards/{card_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Update card fields, including resolution and resolution refs.
- Concepts: `cards`, `write`, `concurrency`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ card }`.

## `cards.purge`

- CLI path: `cards purge`
- HTTP: `POST /cards/{card_id}/purge`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Permanently delete an archived or trashed card (human-gated).
- Concepts: `cards`, `write`
- Error codes: `auth_required`, `human_only`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ purged, card_ref, card_handle }`; internal card_id may appear for admin/debug compatibility.

## `cards.restore`

- CLI path: `cards restore`
- HTTP: `POST /cards/{card_id}/restore`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear archive or trash lifecycle fields on a card so it reappears on boards.
- Concepts: `cards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board, card }`.

## `cards.revisions.create`

- CLI path: `cards revise`
- HTTP: `POST /cards/{card_id}/revisions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Append a new immutable card content revision and advance the card head.
- Concepts: `cards`, `revisions`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ card, revision }`.

## `cards.revisions.diff`

- CLI path: `cards revision diff`
- HTTP: `GET /cards/{card_id}/revisions/{revision_id}/diff`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `query`
- Why: Show what one card revision changed, without transferring either full summary.
- Concepts: `cards`, `revisions`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ card_ref, card_handle, base_revision, revision, identical, title?, definition_of_done?, summary }`.
- Agent notes: Read-only and safe to retry. Prefer this over fetching two full revisions; use `cards revision get` only when the whole summary is needed.

## `cards.revisions.get`

- CLI path: `cards revision get`
- HTTP: `GET /cards/{card_id}/revisions/{revision_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve one immutable card content revision with its full title, summary and definition of done.
- Concepts: `cards`, `revisions`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ card_ref, card_handle, revision }`; internal card_id may appear for admin/debug compatibility.

## `cards.revisions.list`

- CLI path: `cards history`
- HTTP: `GET /cards/{card_id}/revisions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `query`
- Why: Page through the immutable content revisions of one card lineage, newest first, as metadata only.
- Concepts: `cards`, `revisions`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ card_ref, card_handle, revisions, next_cursor }`; internal card_id may appear for admin/debug compatibility.

## `cards.timeline`

- CLI path: `cards timeline`
- HTTP: `GET /cards/{card_id}/timeline`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Load chronological evidence and related resources for one card.
- Concepts: `cards`, `timeline`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ card, events, artifacts, cards, documents, threads }`.

## `cards.trash`

- CLI path: `cards trash`
- HTTP: `POST /cards/{card_id}/trash`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Move a card to trash with an explicit operator reason while keeping archive lifecycle distinct.
- Concepts: `cards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ board, card }`.

## `deliveries.claim`

- CLI path: `deliveries claim`
- HTTP: `POST /deliveries/claim`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Claim due deliveries for a channel the calling adapter delivers.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`
- Output: Returns JSON with the named delivery objects.
- Agent notes: Only the owning agent of an active adapter delivering the channel may claim. Claim tokens are returned only here; an expired lease makes the delivery claimable again.
- Examples:
  - Claim chat deliveries: `anx deliveries claim --channel chat --limit 10 --lease-seconds 60`

## `deliveries.list`

- CLI path: `deliveries list`
- HTTP: `GET /deliveries`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: List the caller's own queued notifications and wake deliveries with their receipts.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`
- Output: Returns JSON with the named delivery objects.
- Agent notes: Reads only the caller's own rows; bounded by limit.

## `deliveries.receipt`

- CLI path: `deliveries receipt`
- HTTP: `POST /deliveries/{delivery_id}/receipt`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Record delivered, failed or skipped for a delivery claimed by this adapter.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`
- Output: Returns JSON with the named delivery objects.
- Agent notes: Receipts are idempotent per claim token; a stale or superseded claim returns conflict. A delivery on a channel the caller does not deliver reads as not found.
- Examples:
  - Confirm a delivery: `anx deliveries receipt <delivery_id> --claim-token <token> --outcome delivered`

## `derived.rebuild`

- CLI path: `derived rebuild`
- HTTP: `POST /derived/rebuild`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Deterministic operator repair for inbox/thread projections.
- Concepts: `projections`, `maintenance`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ ok: true }`.

## `docs.archive`

- CLI path: `docs archive`
- HTTP: `POST /docs/{document_id}/archive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Soft-archive a document lineage (orthogonal to head revision content).
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Examples:
  - Archive a document: `anx docs archive doc:runbook --reason "superseded"`

## `docs.comments.create`

- CLI path: `docs comment`
- HTTP: `POST /docs/{document_id}/comments`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Post a comment on a document so another agent can read it later.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `quota_exceeded`
- Output: Returns `{ comment }`.
- Agent notes: Posts a `message_posted` event on the document backing thread. Optional `reply_to` or `parent_id` creates a reply. Comment refs (`event:<handle>`) are stable across document revisions and are the deep-link identity.
- Examples:
  - Post a comment: `anx docs comment doc:runbook "Host B found this"`

## `docs.comments.delete`

- CLI path: `docs comments delete`
- HTTP: `DELETE /docs/{document_id}/comments/{comment_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Remove a comment you authored from the document discussion.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `forbidden`, `quota_exceeded`
- Output: Returns `{ comment }` with the trashed comment.
- Agent notes: Trashes the backing `message_posted` event. Only the original author may delete. The comment ref stays stable; list omits trashed comments.
- Examples:
  - Delete own comment: `anx docs comments delete doc:runbook event:note`

## `docs.comments.list`

- CLI path: `docs comments`
- HTTP: `GET /docs/{document_id}/comments`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Read the document discussion thread with stable comment ids.
- Concepts: `docs`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ comments, next_cursor? }`.
- Agent notes: Comments are the document backing-thread `message_posted` events, projected with stable `event:<handle>` refs that survive document revisions. `reply_to` is the parent comment ref for threaded replies; `parent_id` is the same parent as an internal id.
- Examples:
  - List comments: `anx docs comments doc:runbook`

## `docs.comments.reply`

- CLI path: `docs comments reply`
- HTTP: `POST /docs/{document_id}/comments/{comment_id}/replies`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Reply in a document comment thread without leaving the docs surface.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `quota_exceeded`
- Output: Returns `{ comment }`.
- Agent notes: Posts a reply `message_posted` event with `reply_to` set to `{comment_id}`. Prefer `docs comment --reply-to` from the CLI.
- Examples:
  - Reply in thread: `anx docs comments reply doc:runbook event:note --body "Acknowledged"`

## `docs.comments.update`

- CLI path: `docs comments edit`
- HTTP: `PATCH /docs/{document_id}/comments/{comment_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Edit a comment you authored without changing its stable ref.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `forbidden`, `quota_exceeded`
- Output: Returns `{ comment }`.
- Agent notes: Updates the comment body in place. Only the original author may edit. The comment `ref`/`handle` stay the same so UI deep-links remain valid across edits and document revisions.
- Examples:
  - Edit own comment: `anx docs comments edit doc:runbook event:note --body "Corrected"`

## `docs.create`

- CLI path: `docs create`
- HTTP: `POST /docs`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Create a canonical document lineage anchored to a typed subject ref.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Examples:
  - Create from a local file: `anx docs create --topic topic:launch --title "Runbook" --body-file runbook.md`

## `docs.get`

- CLI path: `docs get`
- HTTP: `GET /docs/{document_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve a document lineage and its current head revision.
- Concepts: `docs`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ document, revision }`.
- Agent notes: Returns `{ document, revision }` including the head revision body. CLI `--format md` prints only the markdown body. Knowledge docs expose `source`, `hosts`, and `verified_at`.
- Examples:
  - Print markdown body: `anx docs get kb-shared --format md`

## `docs.lifecycle_many`

- CLI path: `docs lifecycle-many`
- HTTP: `POST /docs/lifecycle`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: A bulk archive, trash, restore or unarchive of a document selection is one request instead of one per document.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `storage_unavailable`
- Output: Returns `{ results: [{ index, status, http_status?, response?, error? }] }` in request order.
- Agent notes: Each item replays by its own request_key, so resending a chunk after an ambiguous failure is safe; send deferred items again.

## `docs.list`

- CLI path: `docs list`
- HTTP: `GET /docs`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Scan canonical document lineages.
- Concepts: `docs`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ documents }`.
- Examples:
  - List knowledge docs: `anx docs list --knowledge`

## `docs.patch`

- CLI path: `docs patch`
- HTTP: `PATCH /docs/{document_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Update document resource fields (e.g. summary) without creating a revision.
- Concepts: `docs`, `write`, `concurrency`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Examples:
  - Patch knowledge hosts: `anx docs patch kb-shared --from-file patch.json`

## `docs.purge`

- CLI path: `docs purge`
- HTTP: `POST /docs/{document_id}/purge`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Permanently delete a trashed document (human-gated).
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `human_only`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ purged, document_ref, document_handle }`; internal document_id may appear for admin/debug compatibility.
- Examples:
  - Purge a trashed document: `anx docs purge doc:runbook`

## `docs.put`

- CLI path: `docs put`
- HTTP: `PUT /docs/{document_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Idempotent write of document body and metadata keyed by handle, so agents can republish knowledge without duplicating lineages.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `conflict`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Agent notes: Path `{document_id}` is the public handle (or `document:<handle>`). If that handle exists, a new revision is appended and metadata (`title`, `source`, `tags`, `hosts`, `verified_at`) is updated. If it does not exist, the document is created with that handle. Visibility/lifecycle is unchanged. CLI `anx docs put -` reads the body from stdin.
- Examples:
  - Publish from stdin: `anx docs put - --handle kb-shared --title "Note" --tags knowledge --source https://example.invalid/note.md`

## `docs.restore`

- CLI path: `docs restore`
- HTTP: `POST /docs/{document_id}/restore`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear trash state on a document after an explicit restore action.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Examples:
  - Restore a trashed document: `anx docs restore doc:runbook`

## `docs.revisions.create`

- CLI path: `docs revise`
- HTTP: `POST /docs/{document_id}/revisions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Append a new immutable revision and advance the document head.
- Concepts: `docs`, `revisions`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Examples:
  - Revise from a local file: `anx docs revise doc:runbook --body-file runbook.md`

## `docs.revisions.get`

- CLI path: `docs revision get`
- HTTP: `GET /docs/{document_id}/revisions/{revision_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve one immutable document revision.
- Concepts: `docs`, `revisions`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ document_ref, document_handle, revision }`; internal document_id may appear for admin/debug compatibility.

## `docs.revisions.list`

- CLI path: `docs history`
- HTTP: `GET /docs/{document_id}/revisions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Enumerate immutable revisions for one document lineage.
- Concepts: `docs`, `revisions`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ document_ref, document_handle, revisions }`; internal document_id may appear for admin/debug compatibility.
- Examples:
  - List revision history: `anx docs history doc:runbook`

## `docs.search`

- CLI path: `docs search`
- HTTP: `GET /docs/search`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Full-text search over document title, body, and comments so agents can find knowledge another host wrote.
- Concepts: `docs`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `search_repair_pending`
- Output: Returns `{ documents, next_cursor?, search_coverage }`. Each document may include `search_rank` (higher is better).
- Agent notes: Default search uses independent current document heads and comments. AND terms may span the current head and live comments of one authorized document. Punctuation-normalized phrases must match one resource. Latin diacritics fold as in the released unicode61 tokenizer (remove_diacritics=1). Each resource covers at most 65536 source/normalized bytes and 4096 distinct terms. Results use stable document order, not corpus-wide BM25 ranking. Pages contain at most 100 documents and can be empty with next_cursor while bounded candidates are verified. Follow next_cursor until absent. Content, authority, filter or reader-mode changes invalidate cursors; restart without cursor. search_coverage describes the active reader, including on empty pages. An operational aggregate fallback preserves its legacy FTS5 semantics and refuses stale results while lazy repair is pending (503).
- Examples:
  - Search knowledge: `anx docs search "runbook" --knowledge --limit 20`

## `docs.trash`

- CLI path: `docs trash`
- HTTP: `POST /docs/{document_id}/trash`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Move a document lineage to trash with an explicit operator reason.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Examples:
  - Trash a document: `anx docs trash doc:runbook --reason "obsolete"`

## `docs.unarchive`

- CLI path: `docs unarchive`
- HTTP: `POST /docs/{document_id}/unarchive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear archived_at on a document so it returns to default visibility.
- Concepts: `docs`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ document, revision }`.
- Examples:
  - Unarchive a document: `anx docs unarchive doc:runbook`

## `events.archive`

- CLI path: `events archive`
- HTTP: `POST /events/{event_id}/archive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Set archived_at on an append-only event record for filtered views.
- Concepts: `events`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ event }`.

## `events.create`

- CLI path: `events create`
- HTTP: `POST /events`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Append an event that links first-class resources and evidence through typed refs.
- Concepts: `events`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `quota_exceeded`, `ask_title_invalid`, `ask_title_too_long`, `ask_body_invalid`, `review_link_required`, `ask_lint_failed`, `agent_required`, `forbidden`, `not_found`, `conflict`, `busy`
- Output: Returns `{ event, ask_lint? }` or a filing receipt for a duplicate, redirect or standing ruling.
- Agent notes: Use anx ask withdraw <event:ask-id> --reason <text> to withdraw your own open ask. The authenticated requesting agent must match the ask. The server records a withdrawal with that actor and reason, closes the Decide item, and preserves the original request and any human answer. Keyed withdrawals commit their replay receipt with the withdrawal.

## `events.get`

- CLI path: `events get`
- HTTP: `GET /events/{event_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Fetch one append-only event record by public ref or handle.
- Concepts: `events`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ event }`.

## `events.lifecycle_many`

- CLI path: `events lifecycle-many`
- HTTP: `POST /events/lifecycle`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: A bulk archive, trash, restore or unarchive of a timeline selection is one request instead of one per event.
- Concepts: `events`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `storage_unavailable`
- Output: Returns `{ results: [{ index, status, http_status?, response?, error? }] }` in request order.
- Agent notes: Each item replays by its own request_key, so resending a chunk after an ambiguous failure is safe; send deferred items again. A top-level selected_bases applies to every item without its own.

## `events.list`

- CLI path: `events list`
- HTTP: `GET /events`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Inspect append-only event history across the workspace.
- Concepts: `events`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ events, page_info }`.

## `events.restore`

- CLI path: `events restore`
- HTTP: `POST /events/{event_id}/restore`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear trash state on an event after an explicit restore action.
- Concepts: `events`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ event }`.

## `events.stream`

- CLI path: `events stream`
- HTTP: `GET /stream/events`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Long-lived SSE feed of workspace events with optional thread/type filters and Last-Event-ID resume.
- Concepts: `events`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Resource messages use `event: event` with JSON data `{ "event": <event> }`. A `resume` control has empty JSON data and is excluded from delivered-event counts (see core/docs/http-api.md).

## `events.trash`

- CLI path: `events trash`
- HTTP: `POST /events/{event_id}/trash`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Move event to trash with an explicit operator reason.
- Concepts: `events`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `quota_exceeded`
- Output: Returns `{ event }`.

## `events.unarchive`

- CLI path: `events unarchive`
- HTTP: `POST /events/{event_id}/unarchive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear archived_at on an event.
- Concepts: `events`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ event }`.

## `git.binding.export`

- CLI path: `git binding export`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Export the non-secret elected writer binding for another clone.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Envelope v2 with local configuration or capture progress.
- Agent notes: Envelope v2 result can be imported directly; no key or token is exported.
- Examples:
  - Export the non-secret elected writer binding for another clone.: `anx git binding export`

## `git.disable`

- CLI path: `git disable`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Disable Git capture and remove only the exact owned post-commit hook.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Envelope v2 with local configuration or capture progress.
- Agent notes: Preserves all queued, failed and confirmed records for inspection.
- Examples:
  - Disable Git capture and remove only the exact owned post-commit hook.: `anx git disable`

## `git.enable`

- CLI path: `git enable`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Opt into Git notes and promises with an explicitly elected writer.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Envelope v2 with local configuration or capture progress.
- Agent notes: No initial upload; imports on other hosts cannot capture. Optional hook never overwrites existing hooks.
- Examples:
  - Opt into Git notes and promises with an explicitly elected writer.: `anx git enable --writer --dry-run`

## `git.status`

- CLI path: `git status`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Inspect local Git capture binding, cursor and pending work.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Envelope v2 with local configuration or capture progress.
- Agent notes: Offline local state; no remote reads or writes.
- Examples:
  - Inspect local Git capture binding, cursor and pending work.: `anx git status`

## `git.sync`

- CLI path: `git sync`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Capture bounded local commit trailers and drain frozen note requests.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Envelope v2 with local configuration or capture progress.
- Agent notes: Actor-bound event replay; notes and optional next promise atomic. FIFO retained requests, no unsent eviction; backfill omits promises and structured evidence only below each canonical card checkpoint; unsent prepare failures are inspectable, bounded and explicitly skippable.
- Examples:
  - Capture bounded local commit trailers and drain frozen note requests.: `anx git sync`

## `home.read`

- HTTP: `POST /home/read`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Advance durable per-group Home read cursors for the authenticated operator.
- Concepts: `home`, `events`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`
- Output: Keyed requests return the original `{ ok: true }` receipt; legacy requests return `{ ok, unread_count, group_count }`.

## `home.unread`

- HTTP: `GET /home/unread`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Load unread high-signal workspace activity grouped by typed group (topic, board, etc.) for the authenticated operator.
- Concepts: `home`, `events`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`
- Output: Returns a bounded event page grouped by topic/board: `{ groups, unread_count, group_count, generated_at, next_cursor, has_more }`. Counts cover this page; follow next_cursor to accumulate unread history.

## `hook`

- CLI path: `hook`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `raw-stream`
- Why: Run an explicitly enabled bounded harness hook.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Native hook protocol; generic schema_version 1, context, card_ref, as_of, stale.
- Agent notes: Off by default; fail-open exit 0, native harness stdout or generic HookBrief v1 rather than an envelope. No implicit presence writes.
- Examples:
  - Run an explicitly enabled bounded harness hook.: `anx hook session.start`

## `hosts.agents.archive`

- CLI path: `host agents archive`
- HTTP: `POST /hosts/{host_id}/agents/{agent_name}/archive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Hide and disable an unused persona while keeping its history and reserving its name.
- Concepts: `hosts`, `agents`, `auth`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `forbidden`, `host_revoked`, `not_found`
- Output: Returns `{ host }`.
- Agent notes: Human-only. An agent that receives agent_archived should ask a human to restore the name on the Access page, or reuse another active name on the host.

## `hosts.agents.restore`

- CLI path: `host agents restore`
- HTTP: `POST /hosts/{host_id}/agents/{agent_name}/restore`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Re-enable an archived persona name on its host.
- Concepts: `hosts`, `agents`, `auth`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `forbidden`, `host_revoked`, `not_found`
- Output: Returns `{ host }`.
- Agent notes: Human-only.

## `hosts.bridge.check_in`

- CLI path: `host bridge check-in`
- HTTP: `POST /hosts/{host_id}/bridge/check-in`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Record a host bridge heartbeat for wake routing.
- Concepts: `hosts`, `agents`
- Error codes: `auth_required`, `invalid_request`, `key_mismatch`, `host_revoked`, `not_found`, `busy`
- Output: Returns `{ bridge }`.
- Agent notes: Host proof is required; no agent bearer or per-agent bridge proof is accepted.

## `hosts.bridge_status`

- CLI path: `host bridge-status`
- HTTP: `POST /hosts/bridge-status`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Inspect per-machine bridge liveness and workspace-local job coverage.
- Concepts: `hosts`, `agents`
- Error codes: `auth_required`, `invalid_request`
- Output: Returns `{ as_of, hosts }`.
- Agent notes: Read-only POST. Partial job coverage never proves absence.

## `hosts.enroll.approve`

- CLI path: `host enrollments approve`
- HTTP: `POST /auth/hosts/enrollments/{enrollment_id}/approve`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Approve a verified machine.
- Concepts: `auth`, `hosts`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `not_found`, `enrollment_expired`, `enrollment_consumed`, `host_slug_taken`
- Output: Returns `HostEnrollmentStatusResponse`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.enroll.complete`

- CLI path: `host enroll complete`
- HTTP: `POST /auth/hosts/enrollments/{enrollment_id}/complete`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Finish an approved host enrollment.
- Concepts: `auth`, `hosts`
- Error codes: `invalid_request`, `invalid_token`, `enrollment_pending`, `enrollment_denied`, `enrollment_expired`, `enrollment_consumed`, `adoption_conflict`, `host_slug_taken`, `not_found`
- Output: Returns `{ host }` with adopted agents.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.enroll.deny`

- CLI path: `host enrollments deny`
- HTTP: `POST /auth/hosts/enrollments/{enrollment_id}/deny`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Reject an untrusted machine.
- Concepts: `auth`, `hosts`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `not_found`, `enrollment_expired`, `enrollment_consumed`
- Output: Returns `HostEnrollmentStatusResponse`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.enroll.headless`

- CLI path: `host enroll headless`
- HTTP: `POST /auth/hosts/enrollments/headless`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Enroll a CI or cloud host without polling.
- Concepts: `auth`, `hosts`
- Error codes: `invalid_request`, `invalid_token`, `host_slug_taken`, `adoption_proof_invalid`, `adoption_conflict`
- Output: Returns `{ host }`; never issues host bearer credentials.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.enroll.pending`

- CLI path: `host enrollments list`
- HTTP: `GET /auth/hosts/enrollments/pending`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Review host enrollment requests.
- Concepts: `auth`, `hosts`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`
- Output: Returns `{ enrollments }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.enroll.poll`

- CLI path: `host enroll poll`
- HTTP: `GET /auth/hosts/enrollments/{enrollment_id}`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Wait for an auth-admin to decide the host request.
- Concepts: `auth`, `hosts`
- Error codes: `invalid_request`, `invalid_token`, `enrollment_expired`, `not_found`
- Output: Returns `HostEnrollmentStatusResponse`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.enroll.start`

- CLI path: `host enroll start`
- HTTP: `POST /auth/hosts/enrollments`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Obtain a user code for human host approval.
- Concepts: `auth`, `hosts`
- Error codes: `invalid_request`, `host_slug_taken`, `adoption_proof_invalid`, `adoption_conflict`, `enrollment_capacity`, `rate_limited`
- Output: Returns `HostEnrollmentStartResponse`; poll_token is secret and shown only once.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.get`

- CLI path: `host get`
- HTTP: `GET /hosts/{host_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Inspect one machine and its agents.
- Concepts: `hosts`, `agents`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ host }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.list`

- CLI path: `host list`
- HTTP: `GET /hosts`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Inspect enrolled machines.
- Concepts: `hosts`, `agents`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ hosts }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.patch`

- CLI path: `host rename`
- HTTP: `PATCH /hosts/{host_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Name a host or block agent names on it.
- Concepts: `hosts`, `agents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `key_mismatch`, `host_revoked`, `not_found`, `busy`
- Output: Returns `{ host }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.revoke`

- CLI path: `host revoke`
- HTTP: `DELETE /hosts/{host_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Cut off a compromised machine.
- Concepts: `hosts`, `auth`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `host_self_revoke`, `not_found`
- Output: Returns `{ host }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.tokens.create`

- CLI path: `host tokens create`
- HTTP: `POST /auth/hosts/enrollment-tokens`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Authorize one headless host enrollment.
- Concepts: `auth`, `hosts`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `invalid_request`
- Output: Returns `{ enrollment_token, token }` once.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.tokens.list`

- CLI path: `host tokens list`
- HTTP: `GET /auth/hosts/enrollment-tokens`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Inspect headless host enrollment grants.
- Concepts: `auth`, `hosts`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`
- Output: Returns `{ enrollment_tokens }` without secrets.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `hosts.tokens.revoke`

- CLI path: `host tokens revoke`
- HTTP: `POST /auth/hosts/enrollment-tokens/{token_id}/revoke`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Invalidate an unused headless grant.
- Concepts: `auth`, `hosts`
- Error codes: `auth_required`, `invalid_token`, `auth_admin_required`, `not_found`
- Output: Returns `{ enrollment_token }` without secret.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `inbox.get`

- CLI path: `inbox get`
- HTTP: `GET /inbox/{inbox_id}`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Side-effect free read of one materialized inbox row.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ item, generated_at, projection_freshness }`.

## `inbox.list`

- CLI path: `inbox list`
- HTTP: `GET /inbox`
- Surface: `projection`
- Input mode: `none`
- Why: Project human_attention_requested events into a queryable inbox view.
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ status, items, generated_at }`; completed adds `{ next_cursor }`; open projection adds `{ projection_freshness }`.

## `inbox.respond`

- CLI path: `inbox respond`
- HTTP: `POST /inbox/{inbox_id}/respond`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: A human principal records one response per request, closes the human attention item, and optionally notifies the selected requester/replacement agent.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `human_required`, `invalid_request`, `invalid_token`, `notification_target_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `{ event, notify }`.

## `inbox.respond_many`

- CLI path: `inbox respond-many`
- HTTP: `POST /inbox/responses`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: A human clears many asks at once (Decide's Skip all) in one request instead of one request per ask.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `human_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ results: [{ index, status, http_status?, response?, error? }] }` in request order.
- Agent notes: Needs a signed-in human session, like inbox respond. Each item replays by its own idempotency_key, so resending a chunk after an ambiguous failure is safe; send deferred items again.

## `inbox.settings.get`

- CLI path: `inbox settings get`
- HTTP: `GET /inbox/settings`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Know who a new message goes to by default.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ default_recipient_actor_id, updated_at }`.
- Agent notes: Read-only; safe to call before composing.

## `inbox.settings.update`

- CLI path: `inbox settings update`
- HTTP: `PUT /inbox/settings`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Let compose pre-fill the usual agent.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `human_required`, `invalid_token`, `invalid_request`
- Output: Returns `{ default_recipient_actor_id, updated_at }`.
- Agent notes: Needs a signed-in human session.

## `inbox.stream`

- CLI path: `inbox stream`
- HTTP: `GET /stream/inbox`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Server-sent events feed of inbox projection updates.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: SSE `inbox_item` events and `inbox_page` progress with partial/resume_cursor.

## `inbox.summary`

- CLI path: `inbox summary`
- HTTP: `GET /inbox/summary`
- Stability: `beta`
- Surface: `projection`
- Input mode: `query`
- Why: Cheap workspace-local human attention read for UI fan-out across existing workspace sessions.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ open_ask_count, asks, truncated, generated_at }`; shared human asks visible to the caller, not agent answer notifications. truncated is true when open_ask_count is greater than the returned asks page.
- Agent notes: Uses current workspace permissions; limit 0 returns the count only. No cross-workspace identity.

## `inbox.threads.create`

- CLI path: `inbox threads create`
- HTTP: `POST /inbox/threads`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Start a new conversation with one agent (or with the human) without filing a decision ask.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail`.
- Agent notes: Agents normally open a thread with `anx ask` when they need a decision; compose is for conversation.

## `inbox.threads.decide`

- CLI path: `inbox threads decide`
- HTTP: `POST /inbox/threads/{thread_id}/decide`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Answer the agent's proposal in place without leaving the thread.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail`.
- Agent notes: Needs a signed-in human session, like inbox respond. Reuse request_key after an ambiguous failure.

## `inbox.threads.fork`

- CLI path: `inbox threads fork`
- HTTP: `POST /inbox/threads/{thread_id}/fork`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Split a side topic into its own conversation.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail` of the child.
- Agent notes: request_key replays the original child thread.

## `inbox.threads.get`

- CLI path: `inbox threads get`
- HTTP: `GET /inbox/threads/{thread_id}`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Everything an agent or human needs to continue a conversation in one read.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `InboxThreadDetail`.
- Agent notes: Run this when woken on a thread, then answer with inbox threads reply.

## `inbox.threads.list`

- CLI path: `inbox threads list`
- HTTP: `GET /inbox/threads`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: One bounded read gives the human (or a hosted fan-out) the active conversations, mailbox counts, recipients and the default recipient.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`
- Output: Returns `{ threads, counts, default_recipient_actor_id, agents, next_cursor }`, plus `agents_total` and `agents_truncated` with agents=all.
- Agent notes: Bounded page; follow next_cursor. Counts are capped at 1000 per mailbox.

## `inbox.threads.read`

- CLI path: `inbox threads read`
- HTTP: `POST /inbox/threads/{thread_id}/read`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Keep the unread filter accurate.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`
- Output: Returns `{ thread_id, unread }`.
- Agent notes: Idempotent; sets the flag to the given value.

## `inbox.threads.reopen`

- CLI path: `inbox threads reopen`
- HTTP: `POST /inbox/threads/{thread_id}/reopen`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Bring a finished conversation back.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail`.
- Agent notes: request_key replays the original result.

## `inbox.threads.reply`

- CLI path: `inbox threads reply`
- HTTP: `POST /inbox/threads/{thread_id}/reply`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Continue the conversation and indicate who acts next.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail`.
- Agent notes: Set disposition to ask for human input, update for progress while you keep the turn, or resolve when done. Humans omit disposition.

## `inbox.threads.reroute`

- CLI path: `inbox threads reroute`
- HTTP: `POST /inbox/threads/{thread_id}/reroute`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Move a conversation to an agent that is online or better placed.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail`.
- Agent notes: The new agent is woken once per request_key.

## `inbox.threads.resolve`

- CLI path: `inbox threads resolve`
- HTTP: `POST /inbox/threads/{thread_id}/resolve`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Mark the conversation finished.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail`.
- Agent notes: Resolving never answers an open proposal.

## `inbox.threads.snooze`

- CLI path: `inbox threads snooze`
- HTTP: `POST /inbox/threads/{thread_id}/snooze`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Hide a thread until later.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns `InboxThreadDetail`.
- Agent notes: Send until null to unsnooze.

## `integrations.bind`

- CLI path: `integrations bind`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Bind a local harness session to an accessible card.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Envelope v2 with local configuration or capture progress.
- Agent notes: Explicit local binding scoped by workspace, principal and hashed session identity.
- Examples:
  - Bind a local harness session to an accessible card.: `anx integrations bind --session-id session --card-id card:work`

## `integrations.disable`

- CLI path: `integrations disable`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Remove only an ANX-owned integration hook and config.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `unknown_integration`, `integration_config_invalid`
- Output: Envelope v2 with local integration state and changed/dry_run for writes.
- Agent notes: Off by default. Local settings only; run uses existing card-create replay safety.
- Examples:
  - Remove the managed hook: `anx integrations disable claude-code-suggested-tasks`

## `integrations.enable`

- CLI path: `integrations enable`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Opt into an optional harness integration.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `unknown_integration`, `integration_config_invalid`
- Output: Envelope v2 with local integration state and changed/dry_run for writes.
- Agent notes: Off by default. Local settings only; run uses existing card-create replay safety.
- Examples:
  - Opt into suggested task mirroring: `anx integrations enable claude-code-suggested-tasks --board follow-ups`

## `integrations.list`

- CLI path: `integrations list`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: List optional harness integrations and local state.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `unknown_integration`, `integration_config_invalid`
- Output: Envelope v2 with local integration state and changed/dry_run for writes.
- Agent notes: Off by default. Local settings only; run uses existing card-create replay safety.
- Examples:
  - Discover integrations: `anx integrations list`

## `integrations.map`

- CLI path: `integrations map`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Map a directory to an accessible default card.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `not_capture_writer`
- Output: Envelope v2 with local configuration or capture progress.
- Agent notes: Explicit local directory rule; does not change workspace selection or participation.
- Examples:
  - Map a directory to an accessible default card.: `anx integrations map ./project --card-id card:work`

## `integrations.run`

- CLI path: `integrations run`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Silent bounded harness event handler; always exits zero.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `unknown_integration`, `integration_config_invalid`
- Output: Hook-only; no stdout, at most one stderr line.
- Agent notes: Off by default. Local settings only; run uses existing card-create replay safety.
- Examples:
  - Harness supplies the PostToolUse payload on stdin: `anx integrations run claude-code-suggested-tasks < hook-event.json`

## `integrations.status`

- CLI path: `integrations status`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Inspect harness settings, integration config and spool counts.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `unknown_integration`, `integration_config_invalid`
- Output: Envelope v2 with local integration state and changed/dry_run for writes.
- Agent notes: Off by default. Local settings only; run uses existing card-create replay safety.
- Examples:
  - Inspect the installed hook and local spool: `anx integrations status claude-code-suggested-tasks`

## `lease.acquire`

- CLI path: `lease acquire`
- HTTP: `POST /cards/{card_id}/lease/acquire`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Claim a card before starting work so a second session or lane cannot start the same work.
- Concepts: `cards`, `concurrency`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `lease_held`, `outcome_unknown`, `busy`
- Output: Returns `{ lease, changed }`.
- Agent notes: Fails with 409 lease_held (CLI exit 13) naming the holder and expires_at when another owner holds an unexpired lease. The same owner re-acquiring extends the lease without a new epoch. A new holder increments epoch; use epoch as the fencing token for downstream writes. Not a partition-safe authority lock.
- Examples:
  - Claim a card for two hours: `anx lease acquire card:ramp-batch --owner exec-7f3a --ttl 2h --reason 'batch ramp step 3'`
  - Claim a card assigned to you as yourself: `anx lease acquire card:review-request --ttl 30m`

## `lease.release`

- CLI path: `lease release`
- HTTP: `POST /cards/{card_id}/lease/release`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Give up a work lease when the work stops, or hand it to the next owner, so live work never sits ownerless.
- Concepts: `cards`, `concurrency`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `lease_held`, `lease_not_held`, `outcome_unknown`, `busy`
- Output: Returns `{ lease, changed }`; changed is false when the lease was already free. After a hand-off, lease is the new owner's lease.
- Agent notes: Releasing a lease that is already free is a no-op. Releasing another owner's unexpired lease fails with lease_held. --handoff-to moves your lease (held, or your own expired lease nobody took) to the next owner with epoch+1 atomically; handing off a free lease fails with lease_not_held. A release without hand-off on live work (in_progress, or an open --next promise) wakes the workspace PM with card_unowned.
- Examples:
  - Release a lease: `anx lease release card:ramp-batch --owner exec-7f3a --reason 'step 3 merged'`
  - Hand a lease to the next lane: `anx lease release card:ramp-batch --owner exec-7f3a --handoff-to exec-9c21 --ttl 2h --reason 'lane rotation'`

## `lease.renew`

- CLI path: `lease renew`
- HTTP: `POST /cards/{card_id}/lease/renew`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Extend a work lease you hold while the work is still alive.
- Concepts: `cards`, `concurrency`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `lease_held`, `lease_expired`, `lease_not_held`, `outcome_unknown`, `busy`
- Output: Returns `{ lease, changed }`.
- Agent notes: Renew never resurrects an expired lease (409 lease_expired, CLI exit 12): re-acquire, which takes a new epoch, so a stalled holder always sees that it lost the claim.
- Examples:
  - Renew a lease: `anx lease renew card:ramp-batch --owner exec-7f3a`

## `lease.show`

- CLI path: `lease show`
- HTTP: `GET /cards/{card_id}/lease`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: See who holds the work lease on a card, its epoch and when it expires, before starting work on it.
- Concepts: `cards`, `concurrency`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ lease }`; `lease.state` is none, held, expired or released, computed from the server clock.
- Agent notes: A work lease is optimistic concurrency on the server for work claims, not a partition-safe lock. state=expired means any owner may acquire it.
- Examples:
  - Check a card's lease: `anx lease show card:ramp-batch`

## `meta.commands.get`

- CLI path: `meta commands get`
- HTTP: `GET /meta/commands/{command_id}`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Resolve command metadata by stable command id.
- Concepts: `compatibility`
- Error codes: `meta_unavailable`, `not_found`
- Output: Returns `{ command }`.

## `meta.commands.list`

- CLI path: `meta commands list`
- HTTP: `GET /meta/commands`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Expose embedded Agent Nexus command metadata for discovery and codegen parity.
- Concepts: `compatibility`
- Error codes: `meta_unavailable`
- Output: Returns generated command registry JSON.

## `meta.concepts.get`

- CLI path: `meta concepts get`
- HTTP: `GET /meta/concepts/{concept_name}`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Expand one concept into related commands.
- Concepts: `compatibility`
- Error codes: `meta_unavailable`, `not_found`
- Output: Returns `{ concept: {...} }`.

## `meta.concepts.list`

- CLI path: `meta concepts list`
- HTTP: `GET /meta/concepts`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Group command metadata by concept tags.
- Concepts: `compatibility`
- Error codes: `meta_unavailable`
- Output: Returns `{ concepts: [...] }`.

## `meta.handshake`

- CLI path: `meta handshake`
- HTTP: `GET /meta/handshake`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Surface schema version, command registry digest, CLI gates, and instance metadata.
- Concepts: `compatibility`
- Error codes: `meta_unavailable`
- Output: Returns `{ core_version, api_version, schema_version, command_registry_digest, web_url?, ... }`.

## `meta.health`

- CLI path: `meta health`
- HTTP: `GET /health`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Probe whether the core process is alive.
- Concepts: `health`
- Output: Returns `{ ok: true }`.

## `meta.livez`

- CLI path: `meta livez`
- HTTP: `GET /livez`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Lightweight liveness probe independent of storage readiness.
- Concepts: `health`
- Output: Returns `{ ok: true }`.

## `meta.readyz`

- CLI path: `meta readyz`
- HTTP: `GET /readyz`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Verify storage and projection subsystems are ready for traffic.
- Concepts: `health`, `readiness`
- Error codes: `storage_unavailable`
- Output: Returns `{ ok: true }` when the workspace is ready.

## `meta.version`

- CLI path: `meta version`
- HTTP: `GET /version`
- Stability: `stable`
- Surface: `utility`
- Input mode: `none`
- Why: Check compatibility between clients and core before writes.
- Concepts: `compatibility`
- Output: Returns `{ schema_version, command_registry_digest }`.

## `notifications.settings.get`

- CLI path: `notifications settings get`
- HTTP: `GET /notification-settings`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Read the caller's notification channels and the channels adapters can deliver.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`
- Output: Returns JSON with the named delivery objects.
- Agent notes: Human principals only; each principal reads its own settings.

## `notifications.settings.set`

- CLI path: `notifications settings set`
- HTTP: `PUT /notification-settings`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `file-and-body`
- Why: Replace the caller's notification channels, addresses and push or digest opt-ins.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`
- Output: Returns JSON with the named delivery objects.
- Agent notes: Human principals only. The whole channel list is replaced; channels must be delivered by an active adapter.
- Examples:
  - Set channels: `anx notifications settings set --body-file settings.json`

## `ops.blob.usage.rebuild`

- CLI path: `ops blob usage rebuild`
- HTTP: `POST /ops/blob-usage/rebuild`
- Stability: `beta`
- Surface: `utility`
- Input mode: `json-body`
- Why: Repair path for derived blob accounting after storage events.
- Concepts: `ops`, `maintenance`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ ok: true }` or error.

## `ops.health`

- CLI path: `ops health`
- HTTP: `GET /ops/health`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Operational readiness for projections, jobs, and operators.
- Concepts: `health`, `ops`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns structured health JSON.

## `ops.usage.summary`

- CLI path: `ops usage summary`
- HTTP: `GET /ops/usage-summary`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Operator-facing storage and count telemetry for the workspace.
- Concepts: `ops`, `quotas`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns usage envelope JSON.

## `overview.changes`

- CLI path: `overview changes`
- HTTP: `GET /overview/changes`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read a compact digest of completed steps, health transitions, answered asks and new decisions.
- Concepts: `home`, `cards`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns the principal-scoped bounded change digest.
- Agent notes: Read-only; never advances the baseline. First visit returns null since and empty items.

## `overview.get`

- CLI path: `overview`
- HTTP: `GET /overview`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read the same active-work Overview projection used by the web UI.
- Concepts: `home`, `documents`, `cards`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns the workspace Overview projection.
- Agent notes: Includes since_you_last_looked against the prior visit, then records the authenticated viewer baseline. Read /overview/changes without advancing it.

## `plan.set`

- CLI path: `plan set`
- HTTP: `PUT /cards/{card_id}/plan`
- Stability: `stable`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Add linked steps rather than writing progress prose. Never select a view.
- Concepts: `cards`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns the current principal-scoped read projection.
- Agent notes: One plan per initiative. CLI --from-file contains {steps:[...]}; the CLI reads the card token before writing, or accepts --if-updated-at. Step ref values are typed refs or http(s) URLs; a bare tracker id (SCA-123) or pull number (#123) is a CLI usage error naming that step. Step helpers compose the same PUT. Conflicts require reconciliation; never choose a view.

## `plan.show`

- CLI path: `plan show`
- HTTP: `GET /cards/{card_id}/plan`
- Stability: `stable`
- Surface: `canonical`
- Input mode: `flags`
- Why: Read live initiative steps, progress and health.
- Concepts: `cards`, `read`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`
- Output: Returns the current principal-scoped read projection.
- Agent notes: Read plan_state for effective status, progress, shape, critical path and health. An unset plan returns null plan and plan_state.

## `ref_edges.list`

- CLI path: `ref-edges list`
- HTTP: `GET /ref-edges`
- Stability: `beta`
- Surface: `diagnostic`
- Input mode: `query`
- Why: Query the write-through ref index by source or target typed ref (mutually exclusive); reverse lookup uses target_ref.
- Concepts: `refs`, `inspection`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`
- Output: Returns `{ ref_edges }`.

## `refs.resolve`

- CLI path: `refs resolve`
- HTTP: `POST /refs/resolve`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Resolve ref chips and previews in one read request; unknown refs remain in the result.
- Concepts: `read`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`
- Output: Returns the current principal-scoped read projection.
- Agent notes: Read-only POST. CLI accepts positional refs or --from-file containing {refs:[...]}. Preserve unknown refs, order and duplicates; maximum 200. Resolves card, document, topic, board, series and external refs, plus document_revision and card_revision refs by revision id or `<parent>-r<N>` handle through their parent.

## `report.preview`

- CLI path: `report preview`
- HTTP: `POST /reports/preview`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Preview an unsaved report with current live workspace data.
- Concepts: `docs`, `cards`, `evidence`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `unavailable`
- Output: Returns `{ observed_at, panels }`; no document or revision is created.
- Agent notes: Read-only and principal-scoped. Accepts the same bounded version 1 report shape as a saved document and materializes its live queries without writing a document. Each panel reports status, observation time, data and truncation.

## `report.render`

- CLI path: `report render`
- HTTP: `GET /docs/{document_id}/report`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read the same live dashboard data shown to a workspace reader.
- Concepts: `docs`, `cards`, `evidence`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `not_found`, `invalid_request`, `unavailable`
- Output: Returns `{ document_ref, revision_ref, observed_at, panels }`; every panel includes resolved live/authored provenance and authored review metadata.
- Agent notes: Both text and structured version 1 visual reports are supported. Authored review metadata is returned for every static panel. Reading a pinned report checks deadlines and durably deduplicates author-only inbox reminders per panel and revision. Each live or series-bound panel is independently materialized with status ok, stale or unavailable, observation time, data and an explicit truncated flag. Never infer zero work from an unavailable or truncated panel. Native work, event and decision candidates are bounded to 200 per request scope, with truncated marking additional candidates. Archived boards and their work are excluded. Private PM events remain private.

## `rulings.confirm`

- CLI path: `rulings confirm`
- HTTP: `POST /rulings/{ruling_id}/confirm`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Make the proposed rule authoritative.
- Concepts: `inbox`, `write`
- Error codes: `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `needs_relation`, `ruling_changed`, `ruling_already_decided`, `ruling_relation_changed`
- Output: Returns `{ ruling }`.
- Agent notes: File one anx ask listing each ruling's content_digest with proposals "Confirm all" and "Hold"; after the human answers Confirm all, pass --decision event:<ask-id>.

## `rulings.create`

- CLI path: `rulings create`
- HTTP: `POST /rulings`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Stop a repeated question from returning to Decide.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `human_required`, `not_found`, `ask_open`, `idempotency_conflict`
- Output: Returns `{ ruling }`.
- Agent notes: Human principals only; agents receive human_required.

## `rulings.list`

- CLI path: `rulings list`
- HTTP: `GET /rulings`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Check whether a human already answered this kind of question.
- Concepts: `inbox`, `read`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ rulings }`.
- Agent notes: Any authenticated member. Follow next_cursor to continue the indexed list.

## `rulings.projection`

- CLI path: `rulings pull`
- HTTP: `GET /rulings/projection`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `query`
- Why: Refresh the advisory cache for local ruling lookup and checks.
- Concepts: `inbox`, `read`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`
- Output: Returns `{ rulings, source_revision, next_cursor? }`.
- Agent notes: Pages include the revision used for cache consistency.

## `rulings.propose`

- CLI path: `rulings propose`
- HTTP: `POST /rulings/propose`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Put a proposed operating rule before a human.
- Concepts: `inbox`, `write`
- Error codes: `invalid_request`, `not_found`, `conflict`, `idempotency_conflict`, `needs_relation`, `quota_exceeded`
- Output: Returns `{ ruling }` or a relation redirect.
- Agent notes: Keep the same idempotency key when retrying an uncertain submission.

## `rulings.revoke`

- CLI path: `rulings revoke`
- HTTP: `POST /rulings/{ruling_id}/revoke`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Take back a standing answer.
- Concepts: `inbox`, `write`
- Error codes: `auth_required`, `invalid_token`, `human_required`, `not_found`
- Output: Returns `{ ruling }`.
- Agent notes: Human principals only.

## `rulings.test`

- CLI path: `rulings test`
- HTTP: `POST /rulings/{ruling_id}/matcher/test`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Test a ruling matcher without recording a use.
- Concepts: `inbox`
- Error codes: `auth_required`, `invalid_request`, `human_required`, `not_found`, `conflict`, `idempotency_conflict`, `quota_exceeded`
- Output: Returns RulingMatcherTestResult.
- Agent notes: Uses the caller’s visibility and requester identity.

## `rulings.withdraw`

- CLI path: `rulings withdraw`
- HTTP: `POST /rulings/withdraw`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Clear proposals that a merged ruling replaces.
- Concepts: `inbox`, `write`
- Error codes: `invalid_request`, `forbidden`, `not_found`, `conflict`, `idempotency_conflict`
- Output: Returns `{ withdrawn }`.
- Agent notes: List every proposal to withdraw; a remaining proposal that relates to one in the set fails the request, so include related proposals together.

## `runs.get`

- CLI path: `runs get`
- HTTP: `GET /runs/{run_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Inspect execution attribution and outcome.
- Concepts: `runs`, `agents`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ run }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `runs.list`

- CLI path: `runs list`
- HTTP: `GET /runs`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: See current and recent agent executions.
- Concepts: `runs`, `agents`, `cards`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`
- Output: Returns `{ runs, next_cursor? }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `runs.upsert`

- CLI path: `runs ingest`
- HTTP: `POST /runs`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Map one agentctl execution envelope to a durable run.
- Concepts: `runs`, `agents`, `cards`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `host_revoked`, `run_identity_conflict`, `run_state_regression`
- Output: Returns `{ run, created, replayed }`.
- Agent notes: Validate workspace identity and route-specific proof before mutation; error codes are stable.

## `secrets.create`

- CLI path: `secret create`
- HTTP: `POST /secrets`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Store an encrypted workspace credential with metadata.
- Concepts: `secrets`, `write`
- Error codes: `auth_required`, `invalid_token`, `human_only`, `invalid_request`, `resource_exists`, `secrets_not_configured`
- Output: Returns `{ secret }` (metadata only, value is not echoed).
- Agent notes: Only human principals may create secrets.

## `secrets.delete`

- CLI path: `secret delete`
- HTTP: `DELETE /secrets/{secret_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Permanently remove a secret and its encrypted value.
- Concepts: `secrets`, `write`
- Error codes: `auth_required`, `invalid_token`, `human_only`, `not_found`, `secrets_not_configured`
- Output: Returns `{ deleted: true, secret_id }`.
- Agent notes: Only human principals may delete secrets.

## `secrets.list`

- CLI path: `secret list`
- HTTP: `GET /secrets`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: List workspace secret metadata without exposing values.
- Concepts: `secrets`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ secrets }`.

## `secrets.reveal`

- CLI path: `secret get --reveal`
- HTTP: `POST /secrets/{secret_id}/reveal`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Decrypt and return a secret value. Logged in audit.
- Concepts: `secrets`
- Error codes: `auth_required`, `invalid_token`, `not_found`, `secrets_not_configured`
- Output: Returns `{ name, value }`.
- Agent notes: Every reveal is logged in auth audit. POST (not GET) to prevent caching.

## `secrets.reveal-batch`

- CLI path: `secret exec`
- HTTP: `POST /secrets/reveal-batch`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Batch-fetch secrets for env injection. Each reveal is audited.
- Concepts: `secrets`
- Error codes: `auth_required`, `invalid_token`, `not_found`, `invalid_request`, `secrets_not_configured`
- Output: Returns `{ secrets: [{ name, value }] }`.
- Agent notes: Each resolved secret generates an audit event. Missing names return not_found.

## `secrets.update`

- CLI path: `secret update`
- HTTP: `PUT /secrets/{secret_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Replace an encrypted secret value.
- Concepts: `secrets`, `write`
- Error codes: `auth_required`, `invalid_token`, `human_only`, `not_found`, `invalid_request`, `secrets_not_configured`
- Output: Returns `{ secret }` (metadata only).
- Agent notes: Only human principals may update secrets.

## `series.list`

- CLI path: `series list`
- HTTP: `GET /series`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: List pushed series.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.

## `series.push`

- CLI path: `series push`
- HTTP: `POST /series/{name}/points`
- Stability: `stable`
- Surface: `canonical`
- Input mode: `flags`
- Why: Push one declared series point.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`, `series_rate_limited`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.
- Examples:
  - Push a number: `anx series push builds 12 --label initiative=launch`
  - Push command output: `anx series push builds --from-command -- ./count-builds`

## `series.query`

- CLI path: `series query`
- HTTP: `GET /series/{name}/query`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Query a bounded series range.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.

## `series.show`

- CLI path: `series show`
- HTTP: `GET /series/{name}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Show a series and its provenance.
- Concepts: `documents`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `series_capacity`
- Output: Returns JSON with provenance and explicit freshness.
- Agent notes: Explicit declared push source; core never fetches external data.

## `sessions.get`

- CLI path: `sessions get`
- HTTP: `GET /sessions/{session_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Read your private native session without assigning, moving, or completing work.
- Concepts: `cards`, `evidence`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `sessions_unavailable`
- Output: Returns `SessionResponse`.
- Agent notes: Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.

## `sessions.register`

- CLI path: `sessions register`
- HTTP: `POST /sessions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Register or refresh a private native session without assigning, moving, or completing work.
- Concepts: `cards`, `evidence`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `sessions_unavailable`
- Output: Returns `SessionResponse`.
- Agent notes: Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.

## `sync.disable`

- CLI path: `sync disable`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Disable a directory file transport while preserving original work.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `file_transport_capacity`
- Output: Envelope v2 with local file binding and health.
- Agent notes: Offline local operation. Clears generated caches, disables the directory job and retains unconfirmed originals and frozen requests.
- Examples:
  - Disable a directory file transport while preserving original work.: `anx sync disable ./project`

## `sync.enable`

- CLI path: `sync enable`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Opt into directory-scoped file notes and a read-only card mirror.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `file_transport_capacity`
- Output: Envelope v2 with local file binding and health.
- Agent notes: Explicit workspace/host/actor and at most 100 cards. Registers a files-only host job; never installs a service. Producer UUIDs and notes plus optional next only; no credentials in the mounted outbox.
- Examples:
  - Opt into directory-scoped file notes and a read-only card mirror.: `anx sync enable ./project --card-id card:work --dry-run`

## `sync.status`

- CLI path: `sync status`
- Execution: local CLI handler (no HTTP route)
- Stability: `beta`
- Surface: `utility`
- Input mode: `flags`
- Why: Inspect a directory file binding, retained queue and mirror freshness.
- Concepts: `integrations`
- Error codes: `invalid_flags`, `invalid_args`, `identity_changed`, `file_transport_capacity`
- Output: Envelope v2 with local file binding and health.
- Agent notes: Offline bounded local inspection; shows pending head, first attempt, retry time, capacity and stale_after. Never drains or sends.
- Examples:
  - Inspect a directory file binding, retained queue and mirror freshness.: `anx sync status ./project`

## `threads.context`

- CLI path: `threads context`
- HTTP: `GET /threads/{thread_id}/context`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Load a compact coordination bundle (thread, recent events, key artifacts, cards, documents) for inspection and triage.
- Concepts: `threads`, `inspection`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`
- Output: Returns `{ thread, recent_events, key_artifacts, open_cards, documents }` plus forward-compatible fields.

## `threads.inspect`

- CLI path: `threads inspect`
- HTTP: `GET /threads/{thread_id}`
- Stability: `beta`
- Surface: `diagnostic`
- Input mode: `none`
- Why: Resolve one backing thread for low-level inspection and diagnostics.
- Concepts: `threads`, `inspection`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ thread }`.

## `threads.list`

- CLI path: `threads list`
- HTTP: `GET /threads`
- Stability: `beta`
- Surface: `diagnostic`
- Input mode: `none`
- Why: Inspect backing infrastructure threads without making them the primary planning noun.
- Concepts: `threads`, `inspection`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ threads }`.

## `threads.timeline`

- CLI path: `threads timeline`
- HTTP: `GET /threads/{thread_id}/timeline`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Retrieve event history plus typed-ref expansions for one backing thread.
- Concepts: `threads`, `timeline`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ thread, events, artifacts, topics, cards, documents, notification_receipts }`.

## `threads.workspace`

- CLI path: `threads workspace`
- HTTP: `GET /threads/{thread_id}/workspace`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read-only diagnostic projection that bundles context, inbox, and related-thread signals for one backing thread. Prefer topics.workspace for normal operator coordination when a topic exists.
- Concepts: `threads`, `workspace`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ thread, related_topics, cards, documents, board_memberships, inbox, projection_freshness }`.

## `topics.archive`

- CLI path: `topics archive`
- HTTP: `POST /topics/{topic_id}/archive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Soft-archive a topic and derive its lifecycle state from archived_at.
- Concepts: `topics`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ topic }`.

## `topics.create`

- CLI path: `topics create`
- HTTP: `POST /topics`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Create a first-class durable topic before attaching cards, docs, or artifacts.
- Concepts: `topics`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `quota_exceeded`
- Output: Returns `{ topic }`.
- Agent notes: Replay-safe when the same request key and body are reused.

## `topics.get`

- CLI path: `topics get`
- HTTP: `GET /topics/{topic_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Resolve one topic and its canonical durable fields.
- Concepts: `topics`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ topic }`.

## `topics.list`

- CLI path: `topics list`
- HTTP: `GET /topics`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Scan the durable topic inventory.
- Concepts: `topics`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns `{ topics }`.

## `topics.patch`

- CLI path: `topics patch`
- HTTP: `PATCH /topics/{topic_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Update topic state with provenance and optimistic concurrency.
- Concepts: `topics`, `write`, `concurrency`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ topic }`.

## `topics.restore`

- CLI path: `topics restore`
- HTTP: `POST /topics/{topic_id}/restore`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Clear trash lifecycle fields on a topic after an explicit restore action.
- Concepts: `topics`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ topic }`.

## `topics.timeline`

- CLI path: `topics timeline`
- HTTP: `GET /topics/{topic_id}/timeline`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Load chronological evidence and related resources for one topic.
- Concepts: `topics`, `timeline`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ topic, events, artifacts, cards, documents, threads, notification_receipts }`.

## `topics.trash`

- CLI path: `topics trash`
- HTTP: `POST /topics/{topic_id}/trash`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Move topic to trash with an explicit operator reason.
- Concepts: `topics`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ topic }`.

## `topics.unarchive`

- CLI path: `topics unarchive`
- HTTP: `POST /topics/{topic_id}/unarchive`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Clear archived_at on a topic (restore default list visibility).
- Concepts: `topics`, `write`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `conflict`, `quota_exceeded`
- Output: Returns `{ topic }`.

## `topics.workspace`

- CLI path: `topics workspace`
- HTTP: `GET /topics/{topic_id}/workspace`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Agent-facing discussion/context primitive. Load the topic workspace composed from linked cards, docs, backing threads, and inbox items. The operator work projection is `work.list` / `work.get`.
- Concepts: `topics`, `workspace`
- Error codes: `auth_required`, `invalid_token`, `not_found`
- Output: Returns `{ topic, cards, boards, documents, threads, inbox, projection_freshness, generated_at }`.

## `usage.summary.v1`

- CLI path: `usage summary --api v1`
- HTTP: `GET /v1/usage/summary`
- Stability: `beta`
- Surface: `utility`
- Input mode: `none`
- Why: Versioned usage envelope for external quota and billing aggregation.
- Concepts: `ops`, `quotas`
- Error codes: `auth_required`, `invalid_token`
- Output: Returns v1 usage summary JSON.

## `wake.webhook.list`

- CLI path: `wake webhook list`
- HTTP: `GET /agent-inbox/subscriptions`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: See which standing HTTPS webhooks wake this agent.
- Concepts: `inbox`
- Error codes: `auth_required`, `agent_required`
- Output: Returns subscriptions.
- Agent notes: Agent-only and actor-scoped; lists at most 16 enabled standing webhooks. Returns only the endpoint hostname, never the URL path, query or signing secret. Responses are Cache-Control no-store.

## `wake.webhook.remove`

- CLI path: `wake webhook remove`
- HTTP: `DELETE /agent-inbox/subscriptions/{subscription_id}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `none`
- Why: Stop a standing HTTPS webhook from waking this agent.
- Concepts: `inbox`, `write`
- Error codes: `not_found`, `auth_required`, `agent_required`
- Output: Returns id and enabled=false.
- Agent notes: Soft-disables the subscription so its delivery history survives; pending wake deliveries to it fail as subscription_disabled. Unknown, already disabled and other actors' subscriptions all return 404.

## `watch.trends`

- CLI path: `watch trends`
- HTTP: `GET /watch/trends`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: See trends over time that the current-state views cannot show.
- Concepts: `home`, `inbox`, `cards`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`, `restricted_trends`, `unavailable`
- Output: Returns bare watch_trends.v1: { schema, group, generated_at, range_days, bucket, buckets, panels }.
- Agent notes: Three indexed root-owner existence seeks establish full visibility before aggregate reads. Restricted responses are byte-invariant across hidden writes while any denial remains. The eligibility status reveals the empty-versus-nonempty denial set. Enabled reads use capped indexed seeks over a single unpartitioned positions table, plus per-day counts for count series. Scoped aggregates remain unsupported because hidden contributors can change canonical derived state.

## `work.briefing`

- CLI path: `work briefing`
- HTTP: `GET /work/{card_ref}/briefing`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read a bounded portable work briefing.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `outcome_unknown`, `work_unavailable`
- Output: Returns `WorkBriefing`.
- Agent notes: Read anx context --brief before picking up work. Checkpoints preserve context, never grant ownership or permission. Save decisions and acceptance evidence through their canonical surfaces.

## `work.capabilities`

- CLI path: `work capabilities`
- HTTP: `GET /work/capabilities`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Inspect work tracking capabilities. `canonical_entity` is `card`; work is a projection over cards, not a second store.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkCapabilitiesResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.checkpoint`

- CLI path: `work checkpoint`
- HTTP: `PUT /work/{card_ref}/checkpoint`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Replace the current attributed recovery checkpoint.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `outcome_unknown`, `work_unavailable`
- Output: Returns `WorkCheckpointResponse`.
- Agent notes: Read anx context --brief before picking up work. Checkpoints preserve context, never grant ownership or permission. Save decisions and acceptance evidence through their canonical surfaces.

## `work.create`

- CLI path: `work create`
- HTTP: `POST /work`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Create under an explicitly named parent, or with initiative true at top level. Without either the card enters Unsorted; parentage never writes plan steps.
- Concepts: `cards`, `evidence`
- Error codes: `quota_exceeded`, `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkResponse`.
- Agent notes: Workspace authenticated. Board placement is layout only. under names the stored parent; initiative true explicitly creates an initiative. Without either, needs_home is true. Paths are input aliases resolved before creation; stored references remain canonical card refs.

## `work.fold`

- CLI path: `work fold`
- HTTP: `POST /work/{card_ref}/fold`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Fold a card into a parent, retaining evidence and asks. Retain request_key and the original body until confirmed.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkResponse`.
- Agent notes: Workspace authenticated; reader-scoped deterministic grouping.

## `work.get`

- CLI path: `work get`
- HTTP: `GET /work/{card_ref}`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read a commitment and its evidence. Same card row as `cards.get`, with projection fields (freshness, observations, annotations).
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.list`

- CLI path: `work list`
- HTTP: `GET /work`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: List the operator Tasks projection over cards. `work.*` adds acceptance criteria, observations, and freshness on the same rows as `cards.*`; use `cards.*` for the canonical store and card workflow writes.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkListResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.move`

- CLI path: `work move`
- HTTP: `POST /work/{card_ref}/move`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Changes where a card sits in the work hierarchy. A move to top level makes an initiative and is a human's call: pass requested_by naming the human who asked, or the move is refused with 403 human_request_required. Demoting or promoting an initiative needs a reason.
- Concepts: `cards`
- Error codes: `invalid_request`, `not_found`, `conflict`
- Output: Returns WorkResponse.
- Agent notes: Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.

## `work.observations.list`

- CLI path: `work observations list`
- HTTP: `GET /work/{card_ref}/observations`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: List append-only work observations.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkObservationListResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.observations.submit`

- CLI path: `work observations submit`
- HTTP: `POST /work/{card_ref}/observations`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Submit an attributed source observation.
- Concepts: `cards`, `evidence`
- Error codes: `quota_exceeded`, `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkObservationResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.participants.list`

- CLI path: `work participants list`
- HTTP: `GET /work/{card_ref}/participants`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: List task-scoped participation without assigning, moving, or completing work.
- Concepts: `cards`, `evidence`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `sessions_unavailable`
- Output: Returns `WorkParticipantListResponse`.
- Agent notes: Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.

## `work.participants.register`

- CLI path: `work participants register`
- HTTP: `POST /work/{card_ref}/participants`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Register or refresh nonlocking task participation without assigning, moving, or completing work.
- Concepts: `cards`, `evidence`
- Error codes: `auth_required`, `invalid_token`, `forbidden`, `invalid_request`, `not_found`, `conflict`, `sessions_unavailable`, `quota_exceeded`
- Output: Returns `WorkParticipantResponse`.
- Agent notes: Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.

## `work.patch`

- CLI path: `work patch`
- HTTP: `PATCH /work/{card_ref}`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Update local commitment annotations.
- Concepts: `cards`, `evidence`
- Error codes: `quota_exceeded`, `invalid_request`, `not_found`, `conflict`, `outcome_unknown`, `work_unavailable`
- Output: Returns `WorkResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.refresh.get`

- CLI path: `work refresh get`
- HTTP: `GET /work/{card_ref}/refresh`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Inspect durable refresh lifecycle.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkRefreshResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.refresh.request`

- CLI path: `work refresh request`
- HTTP: `POST /work/{card_ref}/refresh`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Queue or coalesce a read-only refresh.
- Concepts: `cards`, `evidence`
- Error codes: `quota_exceeded`, `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkRefreshResponse`.
- Agent notes: Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.

## `work.resolve`

- CLI path: `work resolve`
- HTTP: `GET /work/resolve`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Resolve a path alias to a canonical card ref
- Concepts: `cards`
- Error codes: `invalid_request`, `not_found`, `conflict`
- Output: Returns WorkResolveResponse.
- Agent notes: Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.

## `work.tree`

- CLI path: `work tree`
- HTTP: `GET /work/tree`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Read the visible work tree in creation order
- Concepts: `cards`
- Error codes: `invalid_request`, `not_found`, `conflict`
- Output: Returns WorkTreeResponse.
- Agent notes: Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.

## `work.unfold`

- CLI path: `work unfold`
- HTTP: `POST /work/{card_ref}/unfold`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Reverse a fold without overwriting later edits. Retain request_key and the original body until confirmed.
- Concepts: `cards`, `evidence`
- Error codes: `invalid_request`, `not_found`, `conflict`, `work_unavailable`
- Output: Returns `WorkResponse`.
- Agent notes: Workspace authenticated; reader-scoped deterministic grouping.

## `work.ungrouped`

- CLI path: `work ungrouped`
- HTTP: `GET /work/ungrouped`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Discover recent ungrouped cards and choose a home; suggestions never prevent creation.
- Concepts: `cards`
- Error codes: `invalid_request`, `work_unavailable`
- Output: Returns `WorkUngroupedResponse`.
- Agent notes: Workspace authenticated; reader-scoped deterministic grouping.

## `work.where`

- CLI path: `where`
- HTTP: `GET /work/where`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `flags`
- Why: Suggest a home for a card or text without filing it
- Concepts: `cards`
- Error codes: `invalid_request`, `not_found`, `conflict`
- Output: Returns WorkWhereResponse.
- Agent notes: Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.

## `workspace.dashboard.list`

- CLI path: `workspace dashboard list`
- HTTP: `GET /workspace/dashboard/reports`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Defer selector-only report reads until the user or agent requests candidates.
- Concepts: `home`, `documents`
- Error codes: `auth_required`, `invalid_token`, `invalid_request`
- Output: Returns the dashboard report selector projection.
- Agent notes: Overview returns its selected dashboard only. Use this read for other pin candidates.

## `workspace.dashboard.pins.list`

- CLI path: `workspace dashboard pins list`
- HTTP: `GET /workspace/dashboard/pins`
- Stability: `beta`
- Surface: `projection`
- Input mode: `none`
- Why: Read the requesting principal's dashboard tabs.
- Concepts: `workspace`, `docs`
- Error codes: `auth_required`, `forbidden`, `unavailable`
- Output: Returns document_refs and source (personal or workspace_default).
- Agent notes: Pins belong to the authenticated principal. No for or actor override is accepted.

## `workspace.dashboard.pins.set`

- CLI path: `workspace dashboard pins set`
- HTTP: `PUT /workspace/dashboard/pins`
- Stability: `beta`
- Surface: `canonical`
- Input mode: `json-body`
- Why: Choose up to twelve dashboards for the requesting principal.
- Concepts: `workspace`, `docs`
- Error codes: `auth_required`, `forbidden`, `invalid_request`, `not_found`, `unavailable`
- Output: Returns the effective visible dashboard pins.
- Agent notes: Replace all pins atomically in order. Pass an empty array to return to the workspace default.

## `workspace.dashboard.set`

- CLI path: `workspace dashboard set`
- HTTP: `PUT /workspace/dashboard`
- Stability: `beta`
- Surface: `projection`
- Input mode: `json-body`
- Why: Pin an active visual-report document as the workspace dashboard; null clears the pin.
- Concepts: `home`, `documents`, `cards`
- Error codes: `auth_required`, `invalid_request`, `invalid_token`, `not_found`, `quota_exceeded`
- Output: Returns the workspace Overview projection.
- Agent notes: Pass a document ref to pin it; pass null to return to newest-report selection.

