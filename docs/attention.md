# Since you last looked

`POST /attention/visits` and `GET /attention/changes` are **legacy and CLI-only**.
The web UI does not call them. Do not build new screens on these routes. Watch
reads `GET /brief` and `GET /watch/trends`; Inbox reads `/inbox/threads`. Agents
may still mark only their own visit, as below.

Visits are keyed by principal and stable dashboard document identity, or
`builtin:initiatives`. Document aliases resolve to the same marker. First reads
return null `since` and empty changes. Reads never advance the marker. Agents may mark their own scope only; no request accepts another principal or
a caller timestamp.
The old Overview behavior retains its separate `builtin:overview` baseline.
Out-of-order requests cannot replace a newer visit.

The builtin baseline contains at most 50 authorized work subjects, including
recently closed work, with computed plan-step statuses and loop goal values.
Document baselines use that report's authorized rendered subjects, bounded to
100 subjects, and fail closed if a panel cannot be read. Changes include state,
plan/progress, and loop metric transitions, with before/after values. Deltas
contain only currently readable subjects and never include removed/private
subjects merely because they existed in an older visit. `truncated` reports
bounded coverage.

CLI and other non-UI clients record a dashboard visit with `POST /attention/visits`
and read the changes with `GET /attention/changes?scope_ref=...` or
`anx attention changes --scope-ref builtin:initiatives`. The web UI does not.

The canonical contract is [anx-openapi.yaml](../contracts/anx-openapi.yaml).
