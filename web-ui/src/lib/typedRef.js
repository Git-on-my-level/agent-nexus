const INBOX_SUBJECT_LABELS = {
  topic: "Project",
  card: "Initiative",
  board: "Board",
  document: "Document",
  thread: "Thread",
};

/**
 * Split `prefix:id`. A value with no separator, or an empty side, is not a
 * typed ref.
 *
 * @param {unknown} refValue
 * @returns {{ prefix: string, id: string }}
 */
export function splitTypedRef(refValue) {
  const raw = String(refValue ?? "").trim();
  const separatorIndex = raw.indexOf(":");
  if (separatorIndex <= 0 || separatorIndex >= raw.length - 1) {
    return { prefix: "", id: "" };
  }
  return {
    prefix: raw.slice(0, separatorIndex).trim(),
    id: raw.slice(separatorIndex + 1).trim(),
  };
}

/**
 * The operator noun for a subject ref prefix ("Initiative" for `card:`,
 * "Project" for `topic:`). An unknown prefix is returned unchanged.
 *
 * `Object.hasOwn`, not a bare lookup: a ref whose prefix is `constructor`
 * otherwise renders the Object constructor as the noun.
 *
 * @param {unknown} prefix
 */
export function inboxSubjectNoun(prefix) {
  const key = String(prefix ?? "").trim();
  return Object.hasOwn(INBOX_SUBJECT_LABELS, key)
    ? INBOX_SUBJECT_LABELS[key]
    : key;
}
