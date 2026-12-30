const text = (v) => String(v ?? "").trim();

/** The reader's last persisted message in a thread's entries, or null. */
export function lastHumanMessage(entries) {
  const list = entries ?? [];
  for (let i = list.length - 1; i >= 0; i -= 1) {
    const e = list[i];
    if (e?.kind === "message" && e.actor?.kind === "human") return e;
  }
  return null;
}

/**
 * The persisted reply `draft` would post again word for word, or null. A
 * restored or re-typed draft that matches is almost always a double post.
 * Stops at any intervening agent message so a legitimate repeated short
 * reply in a later turn (e.g. "ok" after the agent answered) is not blocked.
 */
export function repeatsLastReply(draft, entries) {
  const want = text(draft);
  if (!want) return null;
  const list = entries ?? [];
  for (let i = list.length - 1; i >= 0; i -= 1) {
    const e = list[i];
    if (e?.kind !== "message") continue;
    if (e.actor?.kind !== "human") return null;
    return text(e.body) === want ? e : null;
  }
  return null;
}
