export function getProvenanceSources(provenance) {
  if (!Array.isArray(provenance?.sources)) {
    return [];
  }

  return provenance.sources.map((source) => String(source));
}

export function isUnknownProvenance(provenance) {
  return getProvenanceSources(provenance).length === 0;
}

export function hasInferredProvenance(provenance) {
  const sources = getProvenanceSources(provenance);
  return sources.some((source) => source.toLowerCase().includes("inferred"));
}

export function getProvenancePresentation(provenance) {
  if (isUnknownProvenance(provenance)) {
    return {
      unknown: true,
      inferred: false,
      title: "No provenance",
      toneClass: "border-slate-500/20 bg-slate-500/10 text-slate-400",
    };
  }

  const inferred = hasInferredProvenance(provenance);

  return {
    unknown: false,
    inferred,
    title: inferred ? "Inferred provenance" : "Evidence-backed provenance",
    toneClass: inferred
      ? "border-amber-500/20 bg-amber-500/10 text-amber-400"
      : "border-emerald-500/20 bg-emerald-500/10 text-emerald-400",
  };
}

/**
 * Topic provenance as the one-line chip model: the words stay
 * ("Evidence-backed", "Inferred", "No provenance") and sources or notes
 * move to the tooltip.
 *
 * @param {object | null | undefined} provenance
 */
export function topicProvenanceModel(provenance) {
  const presentation = getProvenancePresentation(provenance);
  const sources = getProvenanceSources(provenance);
  const notes =
    typeof provenance?.notes === "string" ? provenance.notes.trim() : "";
  const lead = presentation.unknown
    ? "No provenance"
    : presentation.inferred
      ? "Inferred"
      : "Evidence-backed";
  const title = [
    presentation.title,
    sources.length ? `Based on: ${sources.join(", ")}` : "",
    notes,
    provenance?.by_field ? "Field details are recorded." : "",
  ]
    .filter(Boolean)
    .join(" · ");
  return {
    state: presentation.unknown
      ? "authored"
      : presentation.inferred
        ? "due-for-review"
        : "live",
    class: presentation.unknown || presentation.inferred ? "authored" : "live",
    lead,
    leadBefore: lead,
    authorLabel: "",
    leadAfter: "",
    age: "",
    datetime: "",
    title,
  };
}
