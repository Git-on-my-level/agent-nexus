/**
 * The workspace ask policy on this page: one shared read of
 * `GET /ask-policy` (the active version and pending proposals) for Decide,
 * its rulings and the "How I like to be asked" page, and the writes, which
 * all go through the durable outbox (`askPolicySend.js` sends them).
 *
 * Every write is persisted on this device before it is sent; a storage
 * failure throws and nothing is sent.
 */
import { get, writable } from "svelte/store";
import { coreClient } from "$lib/coreClient";
import { readerScopeKey } from "$lib/readerScope.js";
import { localWorkScope } from "$lib/localWorkScope.js";
import { enqueueLocalMutation } from "$lib/mutationOutbox.js";
import { randomUUID } from "$lib/replayPolicy.js";
import { editBody } from "$lib/askPolicy.js";
import {
  POLICY_CONFIRM,
  POLICY_EDIT,
  POLICY_OPERATIONS,
  POLICY_REJECT,
} from "$lib/askPolicySend.js";

/** The settings draft and its save share this device target. */
export const ASK_POLICY_TARGET = "ask-policy:settings";
export const restoreTarget = (version) => `ask-policy:restore:${version}`;
export const decisionTarget = (version) => `ask-policy:decision:${version}`;

/** `{ state: idle|loading|ready|failed, scope, data }` */
export const askPolicy = writable({ state: "idle", scope: "", data: null });
let inFlight = null;

/** Read once per workspace scope; `force` reads again. */
export function loadAskPolicy({ force = false } = {}) {
  const scope = readerScopeKey();
  const current = get(askPolicy);
  if (!force && current.scope === scope && current.state !== "failed")
    return inFlight?.promise ?? Promise.resolve(current.data);
  askPolicy.set({
    state: current.scope === scope && current.data ? "ready" : "loading",
    scope,
    data: current.scope === scope ? current.data : null,
  });
  const read = {};
  inFlight = read;
  const isCurrent = () => inFlight === read && readerScopeKey() === scope;
  read.promise = (async () => {
    try {
      const data = await coreClient.getAskPolicy();
      if (!isCurrent()) return null;
      askPolicy.set({ state: "ready", scope, data });
      return data;
    } catch {
      if (isCurrent()) askPolicy.update((row) => ({ ...row, state: "failed" }));
      return null;
    } finally {
      if (inFlight === read) inFlight = null;
    }
  })();
  return read.promise;
}

let watching = false;
/** Idempotent: once core confirms a policy write, read the policy again. */
export function watchAskPolicyConfirmations() {
  if (watching || typeof window === "undefined") return;
  watching = true;
  window.addEventListener("anx:mutation-confirmed", (event) => {
    const { operation, scope } = event.detail ?? {};
    if (scope === get(localWorkScope) && POLICY_OPERATIONS.includes(operation))
      void loadAskPolicy({ force: true });
  });
}

function preview(body) {
  const notes = String(body.notes_md ?? "").trim();
  return [
    body.change_note ? `Note: ${body.change_note}` : "",
    notes ? `Notes:\n${notes}` : "Notes: (none)",
    `Rules:\n${JSON.stringify(body.rules, null, 2)}`,
  ]
    .filter(Boolean)
    .join("\n\n");
}

/** Save the page draft. The frozen draft lets confirmation clear it. */
export function enqueuePolicyEdit(draft, { href = "" } = {}) {
  const body = editBody(draft);
  return enqueueLocalMutation({
    key: randomUUID(),
    operation: POLICY_EDIT,
    target: ASK_POLICY_TARGET,
    draft: JSON.parse(JSON.stringify(draft)),
    request: { body },
    href,
    title: "Saved how you like to be asked",
    preview: preview(body),
  });
}

/** Make an older version active again, as a new version. */
export function enqueuePolicyRestore(version, active, { href = "" } = {}) {
  const body = {
    base_version: Number(active?.version) || 0,
    rules: version.rules,
    notes_md: String(version.notes_md ?? ""),
    change_note: `Restore v${version.version}`,
  };
  return enqueueLocalMutation({
    key: randomUUID(),
    operation: POLICY_EDIT,
    target: restoreTarget(version.version),
    request: { body },
    href: href ? `${href}#ask-policy-history` : href,
    title: `Restore version ${version.version}`,
    preview: preview(body),
  });
}

/** Confirm or reject a proposed version, directly as a person. */
export function enqueuePolicyDecision(version, confirm, { href = "" } = {}) {
  return enqueueLocalMutation({
    key: randomUUID(),
    operation: confirm ? POLICY_CONFIRM : POLICY_REJECT,
    target: decisionTarget(version.version),
    request: { version: Number(version.version), body: {} },
    href,
    title: `${confirm ? "Confirm" : "Reject"} preferences change v${version.version}`,
    preview: version.change_note || `Version ${version.version}`,
  });
}
