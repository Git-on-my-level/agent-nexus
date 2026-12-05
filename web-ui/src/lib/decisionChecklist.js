/** Latest complete checklist verdicts, keyed by inbox item. */
const saved = new Map();

export function setItemVerdicts(itemId, verdicts) {
  if (!itemId) return;
  if (Array.isArray(verdicts) && verdicts.length) saved.set(itemId, verdicts);
  else saved.delete(itemId);
}

export function itemVerdicts(itemId) {
  return saved.get(itemId) ?? null;
}
