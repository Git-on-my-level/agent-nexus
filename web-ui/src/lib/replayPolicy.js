import { randomUUID, sha256Hex } from "./cryptoFallback.js";
import policy from "../../../core/internal/replaypolicy/policy.json";

export const replayPolicy = Object.freeze(policy);
export const autoRetryMaxAgeMs =
  policy.autoRetryMaxAgeDays * 24 * 60 * 60 * 1000;

export { randomUUID, sha256Hex };

export function replayExpired(createdAt, now = Date.now()) {
  return (
    !Number.isFinite(createdAt) ||
    createdAt <= 0 ||
    now - createdAt >= autoRetryMaxAgeMs
  );
}
export function expiredReplayError() {
  return Object.assign(
    new Error("The original receipt may no longer be available."),
    {
      replayExpired: true,
      publicMessage:
        "This request is too old for safe retry. It may already have been sent. Copy or edit it, or retry as a new request.",
    },
  );
}

// Strip only transport key locations, never keys inside authored JSON content.
export function requestIntent(request) {
  const value = JSON.parse(JSON.stringify(request));
  delete value.autoDispatchKey;
  delete value.autoReconcileKey;
  for (const body of [
    value,
    value.body,
    value.answer,
    value.creation,
    value.message,
    ...(value.items || []).map((item) => item.body),
  ]) {
    if (!body) continue;
    delete body.request_key;
    delete body.replay_key;
  }
  return value;
}

export async function intentFingerprint(request) {
  const canonical = (value) =>
    Array.isArray(value)
      ? value.map(canonical)
      : value && typeof value === "object"
        ? Object.fromEntries(
            Object.keys(value)
              .sort()
              .map((key) => [key, canonical(value[key])]),
          )
        : value;
  const bytes = new TextEncoder().encode(
    JSON.stringify(canonical(requestIntent(request))),
  );
  return sha256Hex(bytes);
}

// Legacy saved items predate persisted stage seeds. Derive their fallback
// from the durable outbox identity, so independent recovery copies agree.
export async function autoApplyStageKey(entry, stage) {
  if (!["autoDispatch", "autoReconcile"].includes(stage))
    throw new Error("Unknown auto-apply stage.");
  const saved =
    entry.request[stage]?.request_key || entry.request[`${stage}Key`];
  if (saved) return saved;
  if (!entry.key) throw new Error("Saved mutation identity is missing.");
  return sha256Hex(
    new TextEncoder().encode(
      JSON.stringify(["anx:auto-apply:v1", entry.key, stage]),
    ),
  );
}

export function freshRequest(request) {
  const value = JSON.parse(JSON.stringify(request));
  for (const body of [
    value,
    value.body,
    value.answer,
    value.creation,
    value.message,
    ...(value.items || []).map((item) => item.body),
  ]) {
    if (!body) continue;
    for (const field of ["request_key", "replay_key"]) {
      if (field in body) body[field] = randomUUID();
    }
  }
  return value;
}
