import { normalizeDecision } from "$lib/brief.js";

const pageSize = 50;
const maxHops = 5;

export function decisionKeys(decision) {
  const keys = [];
  const add = (value) => {
    if (value) keys.push(String(value));
  };
  add(decision?.inboxItemId);
  add(decision?.ref);
  add(decision?.eventRef);
  for (const member of decision?.batch?.members ?? []) {
    add(member?.inboxItemId);
    add(member?.ref);
    add(member?.eventRef);
  }
  return keys;
}

/** Open asks on screen. A batch counts each member, matching the server total. */
export function askCount(decisions) {
  return (decisions ?? []).reduce((sum, decision) => {
    const count = Number(decision?.batch?.count);
    return sum + (count > 0 ? count : 1);
  }, 0);
}

/** Append decisions the reader has not already been shown, including batch members. */
export function mergeDecisions(base, extra) {
  const seen = new Set();
  const out = [];
  for (const decision of [...(base ?? []), ...(extra ?? [])]) {
    if (!decision) continue;
    const keys = decisionKeys(decision);
    if (keys.some((key) => seen.has(key))) continue;
    for (const key of keys) seen.add(key);
    out.push(decision);
  }
  return out;
}

/**
 * A 404 or 409 means the ask is missing or no longer open. Any other failure
 * stays an error so a blip is not described as a closed ask.
 */
export function directDecisionResult(body, error) {
  if (error) {
    const status = Number(error.status) || 0;
    const code = error.body?.error?.code;
    if (
      status === 404 ||
      status === 409 ||
      code === "not_found" ||
      code === "not_open"
    ) {
      return { status: "gone", decision: null };
    }
    return { status: "error", decision: null };
  }
  const decision = normalizeDecision(body?.decision);
  if (!decision) return { status: "error", decision: null };
  return { status: "open", decision };
}

export async function loadDirectDecision(client, id) {
  try {
    return directDecisionResult(await client.getBriefDecision(id), null);
  } catch (error) {
    return directDecisionResult(null, error);
  }
}

export async function fetchDecisionTotal(client) {
  const body = await client.listBriefDecisions({ limit: 0 });
  const total = Number(body?.total);
  return Number.isFinite(total) && total > 0 ? total : 0;
}

/**
 * The brief's first page is ordered by visible blocks, and this page is
 * ordered by stored blocks, so the next SQL page can repeat rows already on
 * screen. Skip those and keep walking, a few pages at a time.
 */
export async function fetchMoreDecisions(
  client,
  { cursor = "", shown = [] } = {},
) {
  let next = cursor;
  const added = [];
  let total = 0;
  let done = false;
  for (let hop = 0; hop < maxHops; hop += 1) {
    const body = await client.listBriefDecisions({
      limit: pageSize,
      ...(next ? { cursor: next } : {}),
    });
    const page = (Array.isArray(body?.decisions) ? body.decisions : [])
      .map((raw) => normalizeDecision(raw))
      .filter(Boolean);
    const before = shown.length + added.length;
    const merged = mergeDecisions([...shown, ...added], page);
    if (merged.length > before) added.push(...merged.slice(before));
    const reported = Number(body?.total);
    if (Number.isFinite(reported) && reported > 0) total = reported;
    next = typeof body?.next_cursor === "string" ? body.next_cursor : "";
    done = next === "";
    if (added.length > 0 || done) break;
  }
  return { decisions: added, cursor: next, total, done };
}
