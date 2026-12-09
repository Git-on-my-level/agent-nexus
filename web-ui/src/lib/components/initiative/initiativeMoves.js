import { formatTimestamp } from "$lib/time/format.js";

/**
 * Artifacts offered as evidence for a Done move, from a `listArtifacts`
 * answer. Three "Vertical Slice Brief" rows are not a choice: each says when
 * it was made, and adds the id's head when even that repeats.
 *
 * @param {any} result
 * @returns {Array<{ ref: string, title: string }>}
 */
export function evidenceSuggestionsFrom(result) {
  const items = Array.isArray(result?.artifacts)
    ? result.artifacts
    : Array.isArray(result?.items)
      ? result.items
      : [];
  const mapped = items
    .map((artifact) => ({
      ref: artifact.ref || (artifact.id ? `artifact:${artifact.id}` : ""),
      id: String(artifact.id ?? ""),
      name:
        artifact.title ||
        artifact.summary ||
        artifact.name ||
        artifact.filename ||
        [artifact.kind, artifact.media_type].filter(Boolean).join(" · ") ||
        "",
      when: artifact.created_at ? formatTimestamp(artifact.created_at) : "",
    }))
    .filter((entry) => entry.ref);
  const seen = new Map();
  for (const entry of mapped)
    seen.set(entry.name, (seen.get(entry.name) || 0) + 1);
  return mapped.map((entry) => ({
    ref: entry.ref,
    title: [
      entry.name,
      entry.when,
      seen.get(entry.name) > 1 && entry.id ? entry.id.slice(0, 8) : "",
    ]
      .filter(Boolean)
      .join(" · "),
  }));
}

/**
 * A move error as the fix the reader needs. Core's validation names the
 * field; this names what to do.
 *
 * @param {string} raw
 */
export function readableMoveError(raw) {
  const missing = raw.match(/missing or trashed resolution ref "([^"]+)"/i);
  if (missing)
    return `Nothing exists at ${missing[1]}. Evidence must be an existing artifact or event: pick one from the list, or paste the ref of the file or event that proves completion.`;
  if (/must include artifact: or event:/i.test(raw))
    return "Evidence must be an artifact or an event ref (artifact:… or event:…); an initiative ref is not proof.";
  return raw;
}
