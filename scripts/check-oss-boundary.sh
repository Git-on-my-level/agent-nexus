#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Guard public OSS repo against accidental commercial/hosted leaks.
hits="$(git grep -n -E 'ANX_CONTROL_PLANE_BASE_URL|STRIPE_SECRET_KEY|STRIPE_WEBHOOK_SECRET|OAUTH_CLIENT_SECRET' -- . ':!scripts/check-oss-boundary.sh' || true)"
if [[ -n "$hits" ]]; then
  echo "OSS boundary violation detected:" >&2
  echo "$hits" >&2
  exit 1
fi
echo "OSS boundary check passed."
