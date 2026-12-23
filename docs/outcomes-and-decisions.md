# Outcomes and decisions

ANX gives a person two screens: **Inbox**, a flat thread of messages and inline
decisions, and **Watch**, the few numbers that say whether the work is winning.
There is no separate Decide product. `/decide` redirects to `/inbox`. Ask Policy,
how agents may file questions, is `/decide/preferences`. This page describes the
rules that keep Inbox and Watch true. They hold for every agent and every
workspace; none of them is a setting.

The rules share one design choice: a write that would degrade the human's view
is **redirected, not rejected**. It still succeeds, lands where it belongs, and
the response says where. Rejections make agents retry or work around; advice in
a prompt gets skipped.

## Inbox holds only decisions

**One question, one row.** Core, not the client, decides whether an ask is new.
An ask whose requester already has an open ask about the same card, for the
same recipient, with the same title (letters and digits only, case-folded) is
not stored: the response carries the open ask and `deduplicated: true`. The
card is part of the key because a generic title ("Approve this merge?") is a
different question on a different card. An ask that names no card would get a
fresh card each time, so the CLI first looks for the agent's own open ask with
that title anywhere in the workspace and returns it.
`--supersedes event:<old-ask>` withdraws the ask it replaces when the new one
is stored. `--again` files a new ask because the facts changed.

**Telling is not asking.** `anx tell <card> "<headline>" [--body <text>]` is
for anything a person should know that wants no answer: a digest, a finding, a
heads-up. It is stored on the card as a `message_posted` with `kind: fyi` and
listed on Watch under "For your information" (`brief.fyi`, newest ten of the
last week). It never appears as a decision in Inbox and never becomes the card's headline
note. A repeat of one headline on one card by one author collapses into the
newest row with a count, where numbers in the headline are ignored, so a daily
digest is one row that says how often it arrived.

**Review links.** If a human has to look at something to decide (a PR, preview,
screenshot, doc or card), attach it as `review_links` or use
`anx ask --review-link 'Label=URL'`. Inbox shows the links directly below the
question. Core warns by default when an agent files a review ask without a
link. With `ANX_ASK_REVIEW_LINKS=enforce`, core returns HTTP 422 unless the
author records a waiver with `--no-review-link --reason "…"`. One shared
context link can cover a batch.

**Stakes.** `anx ask --irreversible --cost "<text>"` records the asker's claim
about what the decision risks, as `stakes` on the ask. Inbox shows it as
badges so a reader can size a decision before opening it. It is never a sort
key: deadline and blocked work still order the list.

**Sending one back.** A person can mark a decision "Not a decision". That
retires the ask (`POST /asks/{id}/retire`), and the asker reads why in
`anx orient` under "returned to you" (`brief.returned_to_you`).

**Anyone may retire a stale ask.** Retirement is undoable, audited and
announced to the asker, so it needs no special authority. Any live member,
human or agent, may `anx ask retire <ask> --reason <why> --evidence <ref>`.
Rewriting someone's ask (`anx ask revise`) still needs the asker, a human or an
auth-admin agent.

## Standing rulings

A standing ruling is an answer a person made durable, so the same question
never returns to Inbox. There are two kinds.

| Kind             | Made when a person…                        | Covers                                                                                       | What the next asker gets                                                           |
| ---------------- | ------------------------------------------ | -------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| `answer`         | answers and ticks "Always answer this way" | any later ask with the same title, whoever asks                                              | the answer at once (`answered_by_ruling: true`); nothing is stored                 |
| `not_a_decision` | sends an ask back and ticks "Always"       | later asks from the same requester whose title differs only in its numbers (a date, a count) | the content stored as an fyi on the subject (`redirected: tell`); nothing in Inbox |

Matching is exact on purpose. Whether a differently worded question is covered
is a judgment for the asking agent, which reads `anx rulings list` before it
asks; `anx ask` also names up to three rulings that read alike
(`ask_similar_ruling`). Only a person makes or revokes a ruling
(`POST /rulings`, `POST /rulings/{id}/revoke`), from an ask they can read and
have already answered or sent back; every member may read the rulings whose
source ask they can read.
A ruling counts its uses, and the initiative decision card lists it with a
Revoke button, so a person can see what is being answered in their name.
`--again` reaches the
person even when a ruling exists.

## Watch shows outcomes

**A measure is the number an initiative is judged by.**
`anx work measure <card> --label "<plain name>" --direction up|down --target <n> [--series series:<name>] [--unit <unit>]`
stores `metadata.measure`. A producer publishes readings with
`anx series push`; the brief computes `measure` on the initiative from the
series' daily values: the latest reading, the reading about a week earlier,
whether the target is met, and how old the reading is. Watch shows that first,
with the age ("read 4d ago") and no threshold that calls a number stale.
An initiative with a measure and no reading says "No reading", which is the
loudest state a goal can be in: nobody is measuring it.

A measure is separate from a loop's `goal`. A goal makes a card recurring work
with run receipts and loop health. A measure only says how to read an outcome.

**The promise clock stays, as a second axis.** Whether an owner is reporting
on time ("past promise") answers "is anyone carrying this?". The measure
answers "are we winning?". A row with a measure shows the reading first and
lateness as a small badge.

**The headline note is something an owner wrote.** Reminders core writes itself
(ownership fallback, default-promise reminders, the tracking digest) and fyi
notes are never a card's headline note.

## Top-level goals are a person's to set

A person creates or promotes a top-level initiative directly. An agent may
when a person asked, and names them:

```sh
anx work create --title "Cut onboarding time" --initiative --requested-by Dana
anx mv card:retries --root --reason "Independent outcome" --requested-by Dana
```

The name is recorded as the reason of the change, which the person reads under
recent changes. Without a named person:

- a new card is created in **Unsorted** and the response carries
  `redirected: unsorted`, with the command to group it under an existing goal;
- promoting existing work is refused with `human_request_required`, because
  there is nowhere else for a move to land; the agent proposes it with an ask.

Layout is not authority: an agent's card on an initiatives-role board also
waits in Unsorted. Recurring work (a cadence or a goal) is exempt; an agent may
start a loop. ANX cannot verify that a person asked in a chat it never saw, so
the named request is a claim the person can see and reverse, not a proof.

This is why there is no hidden kind of card for coordination plumbing (a lane
home, an audit trail, a standing subject for a digest). Such a card can no
longer become an initiative on an agent's own say; it is grouped under the goal
it serves.

Use `anx ask retire` to return a stale ask and `anx work fold` or `anx work unfold` to organize duplicate initiatives. Accepted legacy groups remain visible.

## Cost

Every read added here is bounded and indexed.

| Read                         | Bound                                                                                   |
| ---------------------------- | --------------------------------------------------------------------------------------- |
| duplicate check on ask       | newest 64 open asks of one requester about one card (`idx_brief_asks_subject`)          |
| ruling check on ask          | two seeks on `idx_standing_rulings_key`                                                 |
| `GET /rulings`               | newest 200 through `idx_standing_rulings_recent`                                        |
| `brief.fyi`                  | newest 40 fyi notes of the last week through `idx_brief_notes_fyi`, shown as at most 10 |
| `brief.returned_to_you`      | 10 rows through `idx_brief_asks_answered`                                               |
| `measure` on initiatives     | one statement over the page's cards, plus at most 31 daily buckets per linked series    |
| superseded batch suggestions | newest 200 open batch suggestions, once per formula run                                 |

### Operating rulings

A standing ruling with `kind: operating` records a decision about workspace or
account operations. An agent proposes it with a pinned date ID, Markdown body,
source quote and an explicit relation to every active ruling in the same topic
and scope. Inbox shows that proposal once. A human confirms it in one action.
Core records the confirmation and the affected statuses in one transaction with
a replay receipt. An agent who receives `needs_relation` can add the missing
declarations and resubmit. Confirmation checks for new active peers before
applying the proposal.

An agent may also confirm by citing an answered ask with `decision_ref`. It
must be a plain ask that was never revised and that the caller can read. Its
title or details must list the ruling's `content_digest`
(`<id>@<16 hex>` over its scope, topic, title, body, quote, source, aliases
and relations). A human principal must have answered exactly "Confirm all" or
"Confirm <id>". Core verifies the answerer and that the digest still matches,
so a reproposed ID with different text needs a new ask, and one ask can confirm several
merged rulings in one human tap. The ruling keeps `decided_for` and
`decision_recorded`, and the ask reference stays in storage. An agent may
withdraw its own unconfirmed proposals (`POST /rulings/withdraw`) as one atomic
set:

- Withdrawing frees their IDs and legacy names, so a merged ruling can carry
  them as aliases.
- Each withdrawn row is archived whole.
- A storage trigger refuses the delete while any other row, hidden or not,
  still refers to one in the set.
- Active and retired rulings change only through revoke or supersession.

Core owns workspace state and enforces uniqueness in that workspace. The CLI
reads authorized workspaces from its local enrollment catalog and combines
their account-scope rulings with the selected workspace's rulings. It warns
when multiple visible rulings claim an ID or alias, and refuses a lookup
or write that uses that ambiguous name. Workspaces that share a topic should publish its
rulings together so one transaction can supersede them. The cache is advisory.
The live ask path continues to apply answer and not-a-decision rulings.

`anx rulings pull` refreshes the projection under the CLI configuration
directory. `list`, `show` and `check` refresh after 15 minutes by default
(`ANX_RULINGS_TTL` accepts a Go duration). If a workspace is unreachable,
these commands use its matching local snapshot and warn with
`rulings_projection_stale`. Use `ruling: R-YYYYMMDD-NN` in instructions.
When the projection endpoint returns 404, the CLI can reuse legacy answer
pages for up to five seconds. It probes the projection again on each read.
`pull` requires an operating projection in the selected workspace, and
`check` requires one in every enrolled workspace it reads.
Run `anx rulings check <path>` for an explicit scan. Checking without paths
requires a tracked `rulings/surfaces.json` with a non-empty `include` array.
A surface configuration matching no tracked regular files exits 2.
`anx rulings check` reports obsolete references and allows the direct superseder
on the same line. A report with findings exits 1. JSON uses the
`rulings_check_findings` error code and stores the report in `error.details`.

`anx rulings import --file index.json` preserves IDs, aliases, source locations
and lifecycle hints. It validates the entire index before submitting proposals
and accepts up to 1,000 entries by default. Set `--max-entries` to use a larger
explicit bound.

An import reaches Decide as one ask, never one card per ruling. Only active
rows are imported; spent, superseded, revoked and historical rows need no
decision and are skipped. `--dry-run` prints each active row's `content_digest`
and a `confirm_ask` text: file it as one `anx ask` with the proposals
`Confirm all` and `Hold`, then rerun with `--decision event:<ask-id>` once the
human answers. The import proposes the active rows not yet in the workspace
and confirms every row on that answer. One ask covers one workspace, so split
an index whose rows target several, and keep each to at most 200 active rows.
If a confirmation is refused, the import withdraws this run's unconfirmed
proposals together, or names them if core refuses that.

Both versions use a non-empty `generated_from` array and a `rulings` array.
Each row includes `id`, `date` matching the ID, `aliases` (which can be empty),
`title`, `status`, `source`, and `origin` (`rulings-file`, `register`, `wave3`,
or `hostctl`).

Version 2 also requires `scope`, `topic`, `body` and `source_quote`. Use
`account` to submit to the selected workspace or `workspace:<alias>` to submit
with workspace scope through a named enrollment. Put relationships in the
optional `relations` array, with a `kind` and `ruling_id` in each object. If you
carry forward a legacy `supersedes` list, include a matching typed relation
for each target. Relation and `superseded_by` targets must exist in the
destination's operating projection or in another row routed to that
destination. Workspace-scoped IDs and aliases are unique within their
destination. Account-scoped names are checked across all enrolled workspaces.
Version 1 uses the selected workspace and derives the proposal metadata from
the heading and legacy supersession fields. It emits a warning naming the
defaults.

Add `--dry-run` to run the same live projection checks and show the count
and first three proposals per target in ruling ID order. The preview can
use host authentication. It skips proposal submission, local cache writes,
and scheduled maintenance.

## Filing policy and matchable rulings

A workspace can set a [filing policy](ask-policy.md). The operator edits it at
`/decide/preferences` (Ask Policy). Core evaluates structured rules at filing
time. A human Skip contributes a signal to the filer's next orient and similar
asks. An operating ruling can carry a shadow matcher for review before a human
activates it. Live answer matchers require workspace opt-in and apply only to
reversible questions with the exact recorded proposal.
