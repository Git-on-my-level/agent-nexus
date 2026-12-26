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
