# Projection maintenance

This runbook covers projection maintenance modes and operational procedures.

## Background

Derived projections (thread views, board workspaces, etc.) are convenience reads derived from canonical state. They are not durable truth but must stay consistent with the event log.

Two maintenance modes:

| Mode         | Behavior                                 | Use case                              |
| ------------ | ---------------------------------------- | ------------------------------------- |
| `background` | Async worker rebuilds dirty projections  | Default, most workloads               |
| `manual`     | Writes queue dirty work, no auto-rebuild | Maintenance windows, operator control |

## Background mode

Default: `ANX_PROJECTION_MODE=background`

Configuration:

| Variable                                | Purpose              | Default |
| --------------------------------------- | -------------------- | ------- |
| `ANX_PROJECTION_MAINTENANCE_INTERVAL`   | Loop tick            | `5s`    |
| `ANX_PROJECTION_MAINTENANCE_BATCH_SIZE` | Projections per tick | `50`    |

Behavior:

- Projection invalidation commits with its canonical mutation; handler wakeups are only latency hints
- Background loop picks up eligible dirty work every interval
- A failed projection retains its original dirty age and visible per-thread error; healthy entries in the batch continue
- Retry eligibility survives restart, with exponential backoff from 5 seconds to a 5-minute cap; new writes retain that delay and success resets it
- Generation-based recovery also applies when a crash removed the queue row before refresh completed
- Explicit rebuild can repair projections that missed incremental dirty markers
- Eventual consistency: projections may lag briefly behind canonical state

Health monitoring via `/ops/health`:

```json
{
  "projection_maintenance": {
    "mode": "background",
    "pending_dirty_count": 3,
    "oldest_dirty_at": "2026-03-24T10:00:00Z",
    "oldest_dirty_lag_seconds": 12,
    "last_error": null
  }
}
```

Key indicators:

- `pending_dirty_count`: backlog size
- `oldest_dirty_lag_seconds`: how far behind the oldest dirty projection is
- `last_error`: most recent failure, if any

Normal operation:

- `pending_dirty_count` fluctuates but trends to zero
- `oldest_dirty_lag_seconds` stays low (single-digit seconds)
- `last_error` is null

Warning signs:

- `pending_dirty_count` grows unbounded
- `oldest_dirty_lag_seconds` exceeds maintenance interval significantly
- `last_error` is set repeatedly

## Manual mode

Enable with `ANX_PROJECTION_MODE=manual`.

Behavior:

- Writes still queue dirty projection records
- Background loop is disabled
- Projections stay stale until explicit rebuild

Use cases:

- Planned maintenance windows
- Debugging projection logic
- Operator-controlled rebuild timing
- High-write periods where async catch-up is deferred

To rebuild a running workspace, supply an authorized workspace bearer to `anx-core`.

```bash
ANX_ACCESS_TOKEN="$ACCESS_TOKEN" anx-core workspace-maintenance rebuild-projections \
  --base-url http://127.0.0.1:8001
```

The command sends `POST /derived/rebuild`. Use `--actor-id` to supply attribution explicitly and `--timeout` for a longer maintenance window.

Or using hosted helper:

```bash
ANX_CORE_BASE_URL=http://127.0.0.1:18001 \
ANX_AUTH_TOKEN=$ACCESS_TOKEN \
scripts/hosted/rebuild-derived.sh --actor-id operator_ws_example
```

The rebuild endpoint:

- Processes eligible queued dirty projections
- Returns an error if a refresh fails or projections remain in retry backoff; it does not report a cleared backlog while delayed work remains
- Safe to call repeatedly

Switching modes at runtime requires restarting the workspace core. The example
below is for OSS self-hosted/operator layouts that use the public systemd unit;
hosted SaaS workspaces are Docker-managed from the private `controlplane/` repo.

```bash
# Update env file
sed -i 's/ANX_PROJECTION_MODE=background/ANX_PROJECTION_MODE=manual/' /etc/anx/workspaces/ws_example.env

# Restart workspace core
sudo systemctl restart anx-core@ws_example
```

## Diagnostic endpoints

### GET /ops/health

Returns projection maintenance status plus readiness.

Loopback-only or authenticated access recommended.

### POST /derived/rebuild

Triggers immediate rebuild of all dirty projections.

Returns rebuild summary:

```json
{
  "rebuilt_count": 42,
  "error_count": 0,
  "duration_ms": 150
}
```

### GET /ops/usage-summary

Workspace usage envelope including document counts.

Not projection-specific but useful for overall health.

## Common scenarios

### Catching up after high-write burst

If `pending_dirty_count` is high but not growing:

1. Confirm `mode=background`
2. Wait for async catch-up
3. Monitor `oldest_dirty_lag_seconds`

If lag is unacceptable:

1. Trigger explicit rebuild: `POST /derived/rebuild`
2. Or temporarily increase batch size

### Projection stuck after error

If `last_error` is set and projections are not advancing:

1. Check error message in logs
2. Identify root cause (schema mismatch, data corruption, etc.)
3. Fix underlying issue
4. Trigger explicit rebuild

### Maintenance window

Before maintenance that modifies canonical state:

1. Switch to manual mode
2. Perform maintenance
3. Trigger explicit rebuild
4. Switch back to background mode
5. Verify catch-up

### After restore

Restore verification includes projection rebuild.

If manual verification is needed after restore:

```bash
./scripts/hosted/verify-restore.sh \
  --instance-root /srv/anx/workspace-restore-drill \
  --core-bin ./core/.bin/anx-core \
  --schema-path ./contracts/anx-schema.yaml
```

## Performance tuning

High-write workloads may benefit from:

- Lower `ANX_PROJECTION_MAINTENANCE_INTERVAL` (more frequent ticks)
- Higher `ANX_PROJECTION_MAINTENANCE_BATCH_SIZE` (more work per tick)

Trade-offs:

- Lower intervals = more CPU, faster catch-up
- Higher batch size = longer tick duration, more memory per tick

Monitor `/ops/health` after tuning. Target is steady-state with `pending_dirty_count` near zero.

## Relation to health reporting

Use `/ops/health` to monitor projection maintenance status:

- mode
- pending_dirty_count
- oldest_dirty_lag_seconds
