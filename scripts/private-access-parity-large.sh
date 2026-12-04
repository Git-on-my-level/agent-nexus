#!/usr/bin/env bash
set -euo pipefail
umask 077

case ${1-} in
    anx|personal|omi) workspace=$1 ;;
    *) echo 'Usage: scripts/private-access-parity-large.sh <anx|personal|omi>' >&2; exit 2 ;;
esac
if (( $# != 1 )); then
    echo 'Expected exactly one workspace name.' >&2
    exit 2
fi

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
state_base=${ANX_PRIVATE_ACCESS_PARITY_STATE_DIR:-/tmp/anx-private-parity-${UID}}
limit=${ANX_PRIVATE_ACCESS_PARITY_TIME_LIMIT:-30m}
source=/tmp/anx-shadow/$workspace.sqlite
if [[ $state_base != /tmp/* || $state_base == /tmp/ ]]; then
    echo 'Parity state must be in a dedicated directory below /tmp.' >&2
    exit 2
fi
if [[ ! $limit =~ ^[1-9][0-9]*[smh]?$ ]]; then
    echo 'Use a positive timeout with optional s, m or h suffix.' >&2
    exit 2
fi

mkdir -p -- "$state_base/$workspace"
state=$state_base/$workspace
if [[ $(realpath -e -- "$state") != "$state" || ! -O $state || $(stat -c '%a' -- "$state") != 700 ]]; then
    echo 'Parity state must be a private directory owned by the invoking user.' >&2
    exit 2
fi
exec 9>"$state/run.lock"
if ! flock -n 9; then
    echo "Parity is already running for $workspace." >&2
    exit 2
fi

source_stamp=$(stat -c '%d:%i:%s:%y' -- "$source")
if [[ -f $state/source-stamp && $(cat -- "$state/source-stamp") != "$source_stamp" ]]; then
    echo 'The parity source changed. Choose a fresh parity state directory.' >&2
    exit 2
fi
printf '%s\n' "$source_stamp" > "$state/source-stamp"
remove_copy() {
    local copy_root=$state/qualification
    if [[ -d $copy_root && $(realpath -e -- "$copy_root") == "$copy_root" &&
          -O $copy_root && -f $copy_root/source.json ]]; then
        rm -f -- "$copy_root/state.sqlite" "$copy_root/state.sqlite-shm" \
            "$copy_root/state.sqlite-wal" "$copy_root/state.sqlite-journal"
    fi
}
if [[ -f $state/result.json ]]; then
    remove_copy
    cat -- "$state/result.json"
    exit 0
fi

echo "Parity output directory $state" >&2
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
bin=$(mktemp -- "$state/anx-core.XXXXXX")
run=$(mktemp -- "$state/progress.XXXXXX")
cleanup() { rm -f -- "$bin" "$run"; }
trap cleanup EXIT
go -C "$repo/core" build -o "$bin" ./cmd/anx-core
set +e
timeout --foreground --preserve-status --signal=TERM --kill-after=10s "$limit" \
    "$bin" storage-maintenance drop-legacy-access-index verify-parity \
    --copy "$source" --state-dir "$state/qualification" \
    | tee -a "$state/progress.jsonl" "$run"
pipeline=("${PIPESTATUS[@]}")
set -e
if (( pipeline[0] || pipeline[1] )); then
    echo "Saved progress in $state. Run the same command to resume." >&2
    if (( pipeline[0] )); then exit "${pipeline[0]}"; fi
    exit "${pipeline[1]}"
fi
tail -n 1 -- "$run" > "$state/result.json.partial"
if grep -Fq '"phase":"paused"' "$state/result.json.partial"; then
    rm -- "$state/result.json.partial"
    echo "Saved progress in $state. Run the same command to resume." >&2
    exit 0
fi
if ! grep -Fq '"complete":true' "$state/result.json.partial"; then
    echo 'Parity exited without a complete result.' >&2
    exit 1
fi
mv -- "$state/result.json.partial" "$state/result.json"
# Keep the source record and reports. Remove only the completed scratch DB
# copied by this job, including its own transient SQLite sidecars.
remove_copy
