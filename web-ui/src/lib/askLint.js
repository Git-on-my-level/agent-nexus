/**
 * Policy findings on a filed ask, for the person deciding it.
 *
 * Core lints an agent's ask against the workspace policy when it is filed
 * and keeps the findings (`lint` on a brief decision). The filer read them as
 * instructions; the reader sees them here as plain facts about the ask, so
 * they can tell which filers follow the preferences. Codes never reach the
 * screen. A "recently skipped" finding is information only: Skip never hides
 * or mutes anything.
 */

const text = (value) => String(value ?? "").trim();

const SEVERITIES = ["info", "warn", "error"];

function normalizeFinding(raw) {
  const code = text(raw?.code);
  if (!code) return null;
  const refs = Array.isArray(raw.fix?.refs)
    ? raw.fix.refs.map(text).filter((ref) => ref.startsWith("event:"))
    : [];
  return {
    code,
    severity: SEVERITIES.includes(raw.severity) ? raw.severity : "warn",
    level: text(raw.level) || "warn",
    field: text(raw.field),
    message: text(raw.message),
    ruling: text(raw.ruling),
    refs: refs.slice(0, 5),
    waived: raw.waived === true,
  };
}

/** `decision.lint`, or null when it has nothing to show. */
export function normalizeLint(raw) {
  if (!raw || typeof raw !== "object") return null;
  const findings = (Array.isArray(raw.findings) ? raw.findings : [])
    .map(normalizeFinding)
    .filter(Boolean);
  const members = (Array.isArray(raw.members) ? raw.members : []).map(
    normalizeLint,
  );
  if (!findings.length && !members.some(Boolean)) return null;
  return {
    policyVersion: Math.max(0, Math.trunc(Number(raw.policy_version) || 0)),
    mode: text(raw.mode) || "warn",
    findings,
    members,
  };
}

/** The ask fields a filer uses to answer the linter, shown beside findings. */
export function normalizeFilerNotes(raw) {
  const waivers = (Array.isArray(raw?.lint_waivers) ? raw.lint_waivers : [])
    .map((waiver) => ({
      code: text(waiver?.code),
      reason: text(waiver?.reason),
    }))
    .filter((waiver) => waiver.code && waiver.reason);
  return { whyDifferent: text(raw?.why_different), lintWaivers: waivers };
}

/** Everything a decision (or a batch member) carries about policy. */
export function askLintFields(raw) {
  return { lint: normalizeLint(raw?.lint), ...normalizeFilerNotes(raw) };
}

/** What each finding says about the ask, to the person deciding it. */
const PLAIN = {
  missing_topic: "No topic, so it can’t be grouped with similar asks.",
  missing_by: "No deadline was given.",
  by_too_far: "The deadline is further out than you allow.",
  missing_default: "No default answer for when you don’t reply.",
  missing_recommendation: "No recommended action.",
  review_link_required:
    "Asks for an approval without a link to what you’d approve.",
  title_too_long: "The title is longer than you allow.",
  too_long: "Longer than your word limit.",
  pointer_only: "Points somewhere else instead of stating the decision.",
  named_pr_without_link: "Mentions a pull request without linking it.",
  too_many_alternatives: "Offers more options than you allow.",
  possible_duplicate: "Looks like another open ask from the same filer.",
  duplicate_other_requester: "Someone else has an open ask like this.",
  recently_skipped: "You recently skipped a similar ask.",
  already_ruled: "A standing ruling may already cover this.",
  batchable: "Could have been grouped with related asks.",
};

/** One finding in plain language, never its code. */
export function findingText(finding) {
  return (
    PLAIN[finding?.code] ||
    text(finding?.message) ||
    "This ask doesn’t follow one of your preferences."
  );
}

/** Information, not a warning: it never counts toward the chip. */
export const isInfo = (finding) =>
  finding?.code === "recently_skipped" || finding?.severity === "info";

/**
 * The chip: "3 policy warnings", or "1 policy note" when every finding is
 * information. Null when there is nothing to show.
 */
export function lintChip(lint) {
  const findings = lint?.findings ?? [];
  if (!findings.length) return null;
  const warnings = findings.filter((finding) => !isInfo(finding)).length;
  const count = warnings || findings.length;
  const noun = warnings ? "warning" : "note";
  return {
    label: `${count} policy ${noun}${count === 1 ? "" : "s"}`,
    tone: warnings ? "warn" : "neutral",
    count,
  };
}

/**
 * The expanded list. `note` is the filer's own words for this finding: a
 * waiver reason, or what changed when it filed a repeat again.
 */
export function findingRows(
  lint,
  { whyDifferent = "", lintWaivers = [] } = {},
) {
  return (lint?.findings ?? []).map((finding) => {
    const waiver = lintWaivers.find((row) => row.code === finding.code);
    return {
      ...finding,
      text: findingText(finding),
      info: isInfo(finding),
      note: waiver?.reason ?? "",
      skipped: finding.code === "recently_skipped",
      explained:
        finding.waived ||
        Boolean(waiver) ||
        (Boolean(whyDifferent) &&
          ["possible_duplicate", "already_ruled"].includes(finding.code)),
    };
  });
}

/** A readable summary for a title attribute or a screen reader. */
export function lintSummaryText(lint) {
  return (lint?.findings ?? []).map(findingText).join(" ");
}
