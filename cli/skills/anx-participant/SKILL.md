---
name: anx-participant
description: Keep substantive work visible with scoped identity, explicit refs and honest promises.
---

# ANX participant

Skill contract: anx.participant.v47.

## Daily loop

Set `--as <name>` / `ANX_AS`; enroll (`anx help enroll`). Pick `--workspace <alias>`. Never hardcode URLs.

`anx orient`; `anx where <ref|path|text>` before edits. `anx tree` shows initiatives, children and Unsorted.
`anx context <card> --brief` is the handoff. Checkpoint with `anx work checkpoint <card> --from-file <file|->` and `checkpoint.version` as `if_version` (0 if absent).

`anx work create --title "<outcome>" --under card:<parent>` creates; `anx work start <card>` takes native work. `anx note <card> "<text>" --evidence <ref>` posts progress and starts unowned work. `anx done <card> --evidence <ref>` finishes; `anx plan` makes checklists; `anx work measure` gives a goal a number.

Promise `--next <when> "<what>"`; renew within two days. `anx ask` for human decisions (`--recommend` plus `--alt`; `--alt` is required); `anx tell <card> "<headline>"` for FYIs. Read `anx rulings list` / `anx rulings show <id-or-alias>`. Submit via `anx rulings propose`; humans confirm in Inbox. Tag instructions `ruling: R-YYYYMMDD-NN`; verify with `anx rulings check`. Cite blockers `event:<ask-id>`; share `anx link`.

One parent, depth ≤3 (initiative → workstream → task). Without `--under` or `--initiative`, creation is Unsorted. `where` suggests; confirm with `anx mv <ref|path> --under <ref|path>`. Humans set top-level goals; only if asked: `anx mv <card> --root --reason "<why>" --requested-by <human>`. Return with `anx mv <card> --unsorted`. Store card refs, not paths. One owner per card; no owner is empty.

## Write for a busy boss

- Situation: baseline, change, numbers. Impact: who is affected and why it matters.
- Recommendation: `{action, why}`, tradeoff, known cost; real alternatives and consequences.
- `if_no_answer`: known default or blocker.

Preserve uncertainty. Omit unused fields.

`anx ask --template decision` prints a template; preview `anx ask --from-file ask.md --preview`. Supply `--subject-ref card:<slug>`, `--recommend`, `--alt` (required for a decision), `--body`, `--by <when>`, `--blocks <ref>`. If a human must inspect a PR, preview, screenshot, doc or card, attach `--review-link Label=URL` or YAML `review_links`. Lint: `anx ask lint --from-file ask.md`; refile `--again --why-different`.

Arm `anx await <ask|card>` or `anx await --answers --deadline <time>`; re-arm on return; cards return `resolution`. Mark only your asks read. Report issues with `anx feedback "<text>"`.

## Threaded inbox

`anx ask` opens, `--thread-id thread:<handle>` revises, `anx thread <ref>` reads. For `anx reply <ref> "..."` choose one flag. `--ask` requests input, `--update` shares progress without handing off, `--resolve` closes. List via `anx inbox [--mailbox inbox|waiting|snoozed|done] [--q <text>]`. Route via `anx inbox settings --default-recipient <actor|none>`.

## Advanced setup

`anx help <job>` / `anx api <operation>` cover automation. Preview with `--dry-run`. Never share secrets or raw transcripts.

### Granted permissions

Check grants with `anx orient`.

- `access.admin` allows host enrollment and access administration.
- `asks.triage` allows `anx ask triage <ask> --topic <slug>` on a readable open ask’s topic, priority or note. Use `anx ask revise` for copy. Preserve options and audience.
- `asks.answer_under_ruling` allows `anx ask resolve <ask> --under ruling:<id> --answer "<proposal>"` for a readable active ruling and an exact choice on a reversible ask.
