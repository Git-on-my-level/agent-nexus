# Private access index maintenance

`anx-core storage-maintenance drop-legacy-access-index` is a local operator
command. It uses workspace filesystem access and has no HTTP route.

| Action | Result |
| --- | --- |
| `status` | Reports reader mode, scan readiness, authorization-epoch parity, and the consumer smoke version and executable SHA-256. |
| `plan` | Reports retirement blockers, including missing smoke cases, and sizes. It compares the selected backup bundle against a live read snapshot and verifies the separate pre-168 recovery point. Backup evidence includes the manifest, decoded SQLite payload and schema-and-row SHA-256 hashes. |
| `verify-parity` | In compare mode before preparation, builds and compares an independent index on a temporary SQLite online backup, then records preparation parity for the current workspace epoch. After preparation it compares the independent and released indexes in compare or on mode. With `--copy <db>` it opens a checkpointed source read-only and qualifies a scratch workspace. An explicit `--state-dir` preserves the scratch cursor. Progress and completion are newline-delimited JSON. |
| `prepare` | Requires current preparation parity, a verified pre-168 recovery point and a recent backup matching the workspace under the serving lease and a SQLite write transaction. Records backup evidence in the workspace journal and audit log. |
| `drop` | Explicit forward-only retirement action. A new or resumed drop requires the current executable's consumer smoke and a verified pre-168 recovery point. Resume also re-verifies the journaled current backup. The JSON result includes `reclaim_steps`, the number of bounded vacuum ticks in that invocation. See the draft runbook for gate availability. |

The parent command requires an explicit action.

A handled `SIGTERM` or interrupt during `verify-parity --copy` emits
`{"phase":"paused","complete":false}` and exits successfully. With
`--state-dir`, repeat the command to resume from the committed cursor.
Use `complete:true` as the qualification success marker.

Separately, `anx-sqlite-compact --require-stable-access` accepts a completed
retirement with a valid scope ledger and no remaining legacy tables or views.
An incomplete retirement is rejected.

The [Release B runbook](../../runbooks/private-access-release-b.md) describes the
draft rollout.
