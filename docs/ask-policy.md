# Workspace ask policy

Core evaluates filing policy and ruling matchers with deterministic code. Policy notes give agents workspace-authored guidance. They are never executed.

## Read and roll out policy

Run `anx policy show` to read the active rules, current enforcement and available proposals. Version 0 preserves existing filing behavior, including the legacy review-link check. A human can initialize a policy using `anx policy init --preset minimal|solo-founder|team` or edit the active version with `anx policy edit`. Supply `--from-file policy.json` for automation. The edit file contains `rules`, `notes_md` and an optional `change_note` and `base_version`. The CLI otherwise reads the active version and opens `$EDITOR`.

The `solo-founder` preset starts in warn mode. After 22 UTC calendar days, missing required review links and normalized duplicates become enforceable. The remaining rules keep warning. New workspaces start at version 0. Use a policy edit to lower strictness or disable automatic ruling effects. Operators can cap lint using `ANX_ASK_LINT=off|warn|enforce`. The existing `ANX_ASK_REVIEW_LINKS=off|warn|enforce` setting retains explicit control of the review-link rule.

The policy accepts typed settings for required fields, review topics and link kinds, length and deadline limits, batching, per-rule lint levels and waivers, and ruling breadth limits. `enforce_after` defers enforce-level rules to that UTC date. `anx orient` includes the active rules and a bounded excerpt of workspace-authored notes.

An agent can offer a JSON Merge Patch using `anx policy propose --patch patch.json --why "Explain the change" --quote "Quote the human" --evidence event:<id>`. Pass `--notes-file` to propose prose. One to eight evidence events must be readable by the proposer. Reviewers see only evidence they can read. The proposal remains available for a decision. Each proposer can keep three pending versions. A human can confirm or reject a version directly. For changes that preserve or tighten enforcement, the proposer can cite a readable, never-revised ask that a human answered exactly `Confirm policy v<N>` or `Reject policy v<N>`. A relaxing version requires a direct human decision. Use `anx policy history` to see version and decision metadata. Older versions retain their digest after their full rules and notes are compacted.

## File or check an ask

Use `anx ask lint --from-file ask.md` to combine local authoring checks with the server's current policy. This sends the draft to the workspace for evaluation. `anx ask --preview` is the offline view of Decide copy and local lint.

A filing may include a topic, an explicit decision clock, a default proposal for reversible asks, review links, and up to eight matcher facets. Use `--facet key=value` with slug keys and values of at most 80 characters. Findings explain missing fields, caps, review links, related open asks, prior skips, and applicable rulings. At enforce, a blocking response includes both the structured findings and a sentence for every blocking problem. Older CLIs can show the prose. Batch rejection rolls back all members and reports their findings together.

If a duplicate's facts changed, use `--again --why-different "Explain the changed facts"`. Where policy permits, use `--waive code=reason` with a reason of at least 10 characters. The legacy review-link waiver is `--no-review-link --reason "Explain the review link exception"`.

A human Skip may include a short reason. It records feedback for the filer. Similar questions can still be filed, and receive an info-level `recently_skipped` finding. Orient shows up to 20 of the reader's own skips from the last 14 days. Core prunes skip signals after 30 days.

## Ask quality lint and provenance

Six deterministic rules check whether a stranger could answer the ask from the card alone. `external_without_link` flags a pointer at material that is not on the card ("see the PR", "described in") with no review link. `circular_recommendation` flags a recommendation that only tells the reader to decide. `vague_plural` flags a count such as "two payments" without that many identifiers, amounts or dates. `unchecked_sources` flags an ask with a subject or review link and neither `checked_sources` nor `missing_context`, and runs only when `ask.provenance` is `require`. `named_source_without_link` flags an issue, ticket, advisory or automation run named with neither a review link nor a checked source. `multiple_decisions` flags a title or recommendation that asks for several decisions while offering at most two answers; file those with `anx ask batch`.

Version 0 also expects a recommended action (`missing_recommendation`), at the same warn level as its situation and options checks. A published policy lists its own required fields in `ask.require`.

`lint.quality` sets their base level. It warns when omitted, matching the baseline lint, so existing agents never meet a new HTTP 422. A workspace opts in with `"lint": {"quality": "enforce"}` to reject such asks with 422, or silences them with `off`. Per-rule levels in `lint.rules`, `enforce_after`, waivers and `ANX_ASK_LINT` still apply. While `lint.quality` is `enforce`, a missing review link is enforced too unless `lint.rules.review_link_required` or `ANX_ASK_REVIEW_LINKS` says otherwise. Lowering `lint.quality` or turning off `ask.provenance` is a relaxing change and needs a direct human decision.

## CEO-brief rules

An ask is a report to a reader who has not followed the work, so it must ramp them up before it asks. Two rules enforce that by default with HTTP 422 (base level enforce unless `lint.mode` is `off`; per-rule levels, `enforce_after`, waivers and `ANX_ASK_LINT` still apply). `placeholder_brief` rejects boilerplate standing in for a brief: generated filler such as "No rationale was supplied." or "No default action was specified.", a field holding only `TBD`, `N/A` or `<context>`, or a bare "Proceed with the request" with neither a reason nor a situation. `approval_brief_incomplete` rejects an approval (`kind: approval`, `anx ask --approval`) without situation and impact. Both name the missing facts in the error. `--force --reason` (`authoring_override_reason`) and `--waive code=reason` override them.

An approval may name only the action to approve: core adds the option "Decline — hold this" instead of filing it as a tell, so callers never invent a placeholder alternative.

## Subject keys

`subject_key` (`--subject-key`) names what is being decided — `github:pr:owner/repo#119`, `multica:SCA-9426`, `loop:loop-audit` — separately from `subject_ref`, the card that gives strategic context. A key is `namespace:value` without spaces, exact and case-sensitive. While an ask with a key is open, filing another with the same key returns the open ask (`deduplicated_by: subject_key`) whatever its title, card or requester; `--supersedes` revises it. Filing with `--supersedes` withdraws the named ask in the same transaction when it is still open, so the human sees one row. It closes the requester's own ask, or another requester's ask that has the same key and card. Any other ask stays open, and an answered ask keeps its answer. The replaced ask reads as `withdrawn` with `superseded_by: event:<new ask>`, and as `superseded` on the inbox timeline. A decision note that cites the key as a ref (`anx note <card> --decided-by <human> --evidence <key>`) or cites the ask marks that ask possibly moot; a decision that cites neither never flags a keyed ask, even when it is the card's only open ask. External adapters close asks by key with `POST /asks/retire` (`anx ask retire --subject-key <key> --reason <text> --evidence <ref>`): every open ask with the key is retired as stale (more than 500 is refused before any change), and nothing open is a success.

Agents record provenance with `--checked-source "ref=note"` (repeatable, at most 16), `--missing-context "<what you could not see>"` and `--category human_decision|ops_hygiene`, or the matching `checked_sources`, `missing_context` and `category` fields. Decide projects them with the ask.

## Propose and test a matcher

An operating ruling may describe a class of asks with one to eight structured predicates and an optional RE2 regex that narrows the match. For example, add `--match topic=workflow-edit --match 'repo~owner/*' --regex '(?i)publish' --effect surface` to a ruling proposal. Use `anx rulings test R-YYYYMMDD-NN --ask-file ask.md` to check a saved matcher. `anx rulings show <id>` displays its frozen history preview. The preview covers up to 500 of the proposer's readable recent asks in 90 days and gates broad rules and proposed automatic answers.

The `title_key` predicate and batching field use lowercase title keys and preserve digits. Exact-title standing rulings also preserve digits. Duplicate lint and recent skip signals group titles with changing numbers.

A human can confirm a matcher live or choose shadow only. In shadow, core records matching filings without applying effects. A human can promote a shadow matcher to live from Standing rulings. Live `surface` adds a lint finding. `tell` files an FYI and `answer` records a verbatim proposal and an FYI for a reversible decision. Workspace policy defaults to `auto_resolve=off`. A live `tell` needs `tell` or `answer_reversible`, and a live `answer` requires `answer_reversible`. Both require direct human confirmation and an expiry within 180 days. If the filer proposed the matcher, the match becomes advice. Batch members receive matcher advice and retain their shared decision workflow. Expiry is fixed when the matcher is proposed. To replace an expired matcher, propose a new ruling with a fresh expiry. A human can revoke the ruling through Decide.

## HTTP

Use `GET /ask-policy` for the active policy and pending proposals. `PUT /ask-policy` takes `base_version`, `rules`, `notes_md` and optional `change_note`. A stale base returns 409. `POST /ask-policy/propose` takes `base_version`, `patch`, optional `notes_md`, `rationale`, `source_quote`, `evidence`, and `idempotency_key`. `POST /ask-policy/{version}/confirm` and `/reject` accept an optional `decision_ref`. `GET /ask-policy/versions` supports `before` and `limit`.

`POST /ask-lint` and `POST /rulings/{ruling_id}/matcher/test` take a sample in the create-event request shape and are read-only. `POST /events` and `POST /asks/batch` return structured `ask_lint` results. A blocking 422 puts findings under `error.ask_lint`, with legacy `review_link_required` when it is the only blocking rule. A response to an inbox item or batch member can include `skip_reason` with `outcome: skipped`.
