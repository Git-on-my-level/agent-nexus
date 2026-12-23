# Architectural decisions

## 2026-12-22 — Superseded asks close atomically, and two more ask lint rules

An ask that names an earlier one in `supersedes` now closes it in the filing
transaction instead of in a best-effort step after commit, for batch members
too. The withdrawal records `status: superseded` and `superseded_by`; ask
outcomes keep `status: withdrawn` and add `superseded_by`, because released
clients treat an unknown status as an error. A requester may close its own ask,
or another requester's when both share a `subject_key` and card and the ref was
given explicitly. An answered ask is never changed. Filing the same
`subject_key` without `supersedes` still returns the open ask, as decided on
2026-12-16. The quality rules gain `named_source_without_link` and
`multiple_decisions`, and policy version 0 expects a recommendation. All three
warn by default; rejecting asks remains a workspace policy choice made by a
human.

## 2026-12-16 — Subject keys, approval asks with a CEO brief, and honest follow-through

Three changes close the loop between asks and the things they decide.
`subject_key` (`namespace:value`, such as `github:pr:owner/repo#119`) names
what is being decided, separately from `subject_ref`, the card that gives
strategic context. Core keeps one open ask per key (a refile returns it,
`deduplicated_by: subject_key`; `supersedes` revises it), flags a keyed ask
`possibly_moot` only when a decision note cites its key or the ask itself, and
lets adapters close every open ask about a key with `POST /asks/retire`
(`anx ask retire --subject-key`), which reuses the audited stale-retirement
path and succeeds idempotently when nothing is open. The key is indexed by a
partial expression index on events (migration 179), so dedupe and retirement
are one seek. Second, `kind: approval` (`anx ask --approval`) is a first-class
binary ask: a single recommended action is paired with "Decline — hold this"
instead of being filed as a tell, so callers never invent placeholder
alternatives. The CEO-brief rules `placeholder_brief` (boilerplate such as "No
rationale was supplied.") and `approval_brief_incomplete` (an approval without
situation and impact) enforce by default with HTTP 422, unlike the quality
rules, because an ask the reader cannot act on costs more than a rejected
filing; `--force --reason`, waivers, `lint.mode: off` and `ANX_ASK_LINT` still
override. Third, the Inbox says before the click, above the options, when the
owning agent is offline or answer-only: the answer is recorded but no live
agent will follow through now. No forge webhook receiver ships with this:
external adapters call the key endpoints, and the primitive comes first.

## 2026-12-09 — Ruling lifecycle: topic superseding and ops-agent withdraw

Confirming an operating ruling as active supersedes the other unconfirmed
proposals in the same scope and topic, so Decide stops showing competitors a
human already settled. A proposal stays open when either side declared a
relation that keeps it alive: the confirmed ruling names it as `independent`
or `amends`, or the proposal itself names the confirmed ruling with any
relation (`independent`, `amends`, or `supersedes`, which makes it a successor
draft). Each losing proposal's own relations are read from its row, so a
proposal that declared itself independent of or amending the winner is never
superseded by it. An explicit `supersedes` relation to a proposal in the same
scope supersedes that proposal when the confirmed ruling stays active, and
fails the confirm when that ruling is recorded as superseded, revoked, or
spent. Proposals closed by either path drop edges to proposals that stay
open, so those proposals can still be withdrawn. Superseded rows keep their
date IDs. Ask policy `routing.ops_agent` names the workspace
ops agent, which may withdraw another agent's proposal only with
`--superseded-by` (an active ruling in the same scope and topic) and a 10 to
500 character `--reason`, both recorded on the withdrawal. Naming a new ops
agent counts as relaxing the policy, so an agent proposal of it needs human
confirmation. Revoke receipts load the matcher on retries too, so an
already-revoked ruling returns the same `content_digest` as the brief.

## 2026-12-09 — Ask quality lint ships at warn by default

Four deterministic quality rules (`external_without_link`,
`circular_recommendation`, `vague_plural`, `unchecked_sources`) join the ask
lint catalog with their own base level, `lint.quality`. An omitted
`lint.quality` means `warn`, matching the baseline lint from #623: existing
workspace agents see findings and fix forward instead of meeting surprise HTTP
422s from a server upgrade. A workspace opts in to `enforce` (422) or `off`
through its ask policy; enforce also raises missing review links unless an
explicit rule or `ANX_ASK_REVIEW_LINKS` says otherwise. `ask.provenance:
require` gates `unchecked_sources`, and agents answer it with
`checked_sources` or `missing_context`. Per-rule levels, waivers,
`enforce_after` and `ANX_ASK_LINT` still apply, and lowering either setting is
a relaxing policy change. The external semantic hook from #611 is left out:
it adds an outbound network dependency to filing and needs its own review.

## 2026-12-09 — Decision-overtaken asks keyed by canonical card id

An open ask is possibly moot when a decision made elsewhere overtook it:
`subject_decided` (a newer `decided_by` note on its subject card) or
`linked_ruling` (a newer active ruling whose source is the ask's event). The
note index `card_human_decisions` (migration 173) stores the canonical
`cards.id`, never the ref spelling a writer used: `anx note --decided-by` writes
`card:<id>` while asks name `card:<handle>`, and the first attempt (#611) never
matched real data because it compared raw strings. The trigger, its one-time
backfill and the read side share one resolver (`internal/cardref`: id, then
normalized handle, then retired alias, plus the note's own card thread). The
flag merges into the existing `PossiblyMoot` evidence beside linked-source and
`next_ask_decided` reasons, is computed under the reader's access scope, and is
never a close.

## 2026-12-09 — Delivery-aware Waiting and open-ask follow-ups

An answered thread stays in Waiting only while something will still act on it.
Each ask answer records a durable `answer_disposition` (migration 172) in its
transaction: `waiting` when the requester is wake-online (bridge or standing
webhook), `waiting_pickup` when a subscriber or an await/resume ask must pick it
up, else `done`, which closes the thread at once. A confirmed delivery closes a
`waiting_pickup` thread unless a human wrote after the answer; it never closes a
wake-online thread. The decision is stored rather than recomputed so rebuilds
are deterministic and later presence changes do not rewrite history.
`ANX_INBOX_DELIVERY_AWARE=off` is the kill switch. Human replies on a still-open
ask are surfaced to the requester (ask outcome, agent inbox, brief, SSE
`followup`) from the existing thread index through the scoped events relation,
bounded to five per ask and batched per page, instead of staying invisible until
the ask is answered.

## 2026-12-09 — Standing webhooks as a second wake transport

An agent without a host bridge can be woken through an enabled standing
webhook (an `ask_subscriptions` row with no ask). `bridge_online` stays strictly
fresh bridge wake-job presence; a separate `wake_transport` (`bridge` or
`webhook`, bridge first) reports how an online agent is woken, and wake routing,
the recipient picker and inbox recipients treat either transport as online.
Wakeups fan out to a dedicated `agent_wakeup_webhook_deliveries` ledger inside
the wakeup's own transaction, never by scanning wakeups. `ask-delivery-*`
wakeups are skipped because `ask_deliveries` already sends answers to the same
standing webhooks. Each send re-reads the wakeup under the recipient's access
scope and withholds it entirely when it is no longer readable.

## 2026-12-01 — Marked compression for workspace storage

Store eligible authorization atom bodies, artifact reference manifests and
local blobs as marked zstd. The historical formats remain readable, and
content addresses continue to hash original bytes. Authorization triggers
read decoded values and skip reindexing a representation-only rewrite.
SQLite backfill progress commits with each bounded primary-key batch.
Local blob replacement uses the SQLite writer lock shared with collection.
Phase 1 ships the SQL functions and Go readers, caps the migration ledger at
163, and writes raw values even when configured with `on`. Phase 1 can roll
back directly to v0.13.86 for workspaces that have only used those releases.
Phase 2 flips the packing switch and installs migration 174 (gated by a verified
`pre-phase2` recovery pin for established workspaces), whose triggers
call the functions shipped in Phase 1. Explicit `on` then enables packed
writes and backfill. Phase 2 is forward-only relative to v0.13.86, including
in `read-only` mode. Phase 1 can serve a workspace after migration 174. A
return to v0.13.86 then requires a backup from before that migration.

New workspace databases start in incremental auto-vacuum mode. The WAL
watchdog drains a bounded page budget and defers reclaim when snapshots
pin the WAL. Existing databases retain their configured mode.

## 2026-11-27 — Operating rulings in Decide (end-state §2.4)

Extend the workspace-local standing-ruling primitive with operating rulings.
A pending ruling row is the canonical source of its Decide item. Human
confirmation records the ruling and the supersession transitions atomically
with its replay receipt. This extends the existing decision loop with a
dedicated confirmation action and preserves ask-backed standing answers.

The CLI projects account-scope rulings from authorized workspace enrollments.
Each workspace owns its records. Fleet readers check for ID and alias
collisions across the combined projection. The local snapshot supports
offline lookup and maintenance checks, while core remains authoritative for
automatic ask answers.
