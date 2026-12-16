const clean = (value) => String(value ?? "").trim();

/**
 * Evidence that an open proposal was overtaken by a decision made elsewhere
 * (possibly_moot from the server), or null. ref names the deciding note or
 * ruling so the reader can see why the thread is flagged.
 */
export function mootNotice(thread) {
  const moot = thread?.possibly_moot;
  if (!moot?.flagged) return null;
  const ref = clean(moot.note_ref) || clean(moot.ruling_ref);
  const label =
    clean(moot.ruling_ref) && !clean(moot.note_ref)
      ? "the ruling"
      : "the deciding note";
  return {
    code: clean(moot.code),
    reason: clean(moot.reason) || "a later decision may have answered this",
    ref,
    label,
    by: clean(moot.decided_by),
    at: clean(moot.decided_at),
  };
}
