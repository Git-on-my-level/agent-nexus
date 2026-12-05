// time-guard: not-display: policy dates are UTC calendar-day wire values (YYYY-MM-DD), compared and sent, never shown here
/**
 * The workspace ask policy as a human reads and edits it: "How I like to be
 * asked". Core owns the policy (`GET/PUT /ask-policy`) and enforces it with
 * deterministic code; these helpers turn its typed rules into plain
 * sentences, diff two versions, map the three plain controls onto the rules,
 * check hand-edited rules before they are sent, and hold the shipped
 * solo-founder preset (data, the same as `anx policy init`).
 *
 * Pure and deterministic: every helper takes what it needs, `now` included.
 */

const text = (value) => String(value ?? "").trim();
const clone = (value) => JSON.parse(JSON.stringify(value ?? {}));
const count = (value) => Math.max(0, Math.trunc(Number(value) || 0));

export const LEVELS = ["off", "warn", "enforce"];

export const STRICTNESS = [
  { value: "off", label: "Off", help: "General checks are off." },
  {
    value: "warn",
    label: "Warn",
    help: "General checks give agents feedback and let the ask through.",
  },
  {
    value: "enforce",
    label: "Enforce",
    help: "General checks send asks back for the agent to fix.",
  },
];

/** The shipped solo-founder preset, as `anx policy init` writes it. */
export function soloFounderPreset(now = Date.now()) {
  const start = new Date(now);
  start.setUTCDate(start.getUTCDate() + 22);
  return {
    schema: 1,
    ask: {
      require: ["topic", "by", "default", "recommendation"],
      approval_topics: [
        "workflow-edit",
        "ui-approval",
        "config-merge",
        "access-grant",
      ],
      review_link: { required_for: "approval" },
      max_title_chars: 100,
      max_words: 250,
      max_alternatives: 3,
      default_after: "48h",
      max_by: "14d",
      tone: "plain",
      batching: { min_group: 3, group_by: ["by", "topic"], level: "warn" },
    },
    lint: {
      mode: "warn",
      enforce_after: start.toISOString().slice(0, 10),
      rules: { review_link_required: "enforce", possible_duplicate: "enforce" },
    },
    rulings: {
      auto_resolve: "off",
      max_history_share: 0.25,
      min_agreement: 0.8,
      max_active_matchers: 200,
    },
    learning: { agents_may_propose: true },
  };
}

/** A placeholder for the notes box: an example, never saved as the reader's words. */
export const NOTES_EXAMPLE =
  "I read these on my phone. Lead with the decision.\nNever ask me to approve a change without a link to it.";

/* ---------- The three plain controls ---------- */

export const strictness = (rules) =>
  LEVELS.includes(rules?.lint?.mode) ? rules.lint.mode : "off";

export function withStrictness(rules, mode) {
  const next = clone(rules);
  next.lint = { ...next.lint, mode: LEVELS.includes(mode) ? mode : "off" };
  return next;
}

export const enforceFrom = (rules) => text(rules?.lint?.enforce_after);

export function withEnforceFrom(rules, date) {
  const next = clone(rules);
  next.lint = { ...next.lint };
  if (/^\d{4}-\d{2}-\d{2}$/.test(text(date))) next.lint.enforce_after = date;
  else delete next.lint.enforce_after;
  return next;
}

/** Something blocks (now or from the date): the date matters only then. */
export const enforcesAnything = (rules) =>
  strictness(rules) === "enforce" ||
  Object.values(rules?.lint?.rules ?? {}).includes("enforce");

/** "Always require a link for approvals": approvals need one, and it blocks. */
export const approvalLinkRequired = (rules) =>
  ["approval", "all"].includes(
    rules?.ask?.review_link?.required_for ?? "approval",
  ) &&
  (rules?.lint?.rules?.review_link_required ?? strictness(rules)) === "enforce";

export function withApprovalLink(rules, on) {
  const next = clone(rules);
  next.ask = { ...next.ask };
  next.lint = { ...next.lint, rules: { ...next.lint?.rules } };
  const current = next.ask.review_link?.required_for;
  if (on) {
    next.ask.review_link = {
      ...next.ask.review_link,
      required_for: current === "all" ? "all" : "approval",
    };
    next.lint.rules.review_link_required = "enforce";
  } else {
    next.lint.rules.review_link_required = "off";
  }
  return next;
}

export const wordCap = (rules) => count(rules?.ask?.max_words);

export function withWordCap(rules, words) {
  const next = clone(rules);
  next.ask = { ...next.ask };
  const n = count(words);
  if (n) next.ask.max_words = Math.min(n, 10_000);
  else delete next.ask.max_words;
  return next;
}

/* ---------- Checking hand-edited rules ---------- */

const CODES = [
  "missing_topic",
  "missing_by",
  "by_too_far",
  "missing_default",
  "missing_recommendation",
  "review_link_required",
  "title_too_long",
  "too_long",
  "pointer_only",
  "named_pr_without_link",
  "too_many_alternatives",
  "possible_duplicate",
  "duplicate_other_requester",
  "recently_skipped",
  "already_ruled",
  "batchable",
  "external_without_link",
  "circular_recommendation",
  "vague_plural",
  "unchecked_sources",
];

const isObject = (value) =>
  value !== null && typeof value === "object" && !Array.isArray(value);

const oneOf =
  (...choices) =>
  (value) =>
    choices.includes(value)
      ? ""
      : `Use one of ${choices.filter(Boolean).join(", ")}.`;
const range =
  (min, max, integer = true) =>
  (value) =>
    typeof value === "number" &&
    value >= min &&
    value <= max &&
    (!integer || Number.isInteger(value))
      ? ""
      : `Enter a ${integer ? "whole " : ""}number from ${min} to ${max}.`;
const boolean = (value) =>
  typeof value === "boolean" ? "" : "Use true or false.";
const distinct =
  (...choices) =>
  (value) =>
    Array.isArray(value) &&
    new Set(value).size === value.length &&
    value.every((item) => choices.includes(item))
      ? ""
      : `Use a list of distinct values from ${choices.join(", ")}.`;
const entries = (field, description) => (value) =>
  Array.isArray(value) &&
  value.length <= 24 &&
  value.every((item) => typeof item === "string" && field(item))
    ? ""
    : `Enter a list of up to 24 ${description}.`;
const date = (value) => {
  if (value === "") return "";
  if (typeof value === "string" && /^\d{4}-\d{2}-\d{2}$/.test(value)) {
    const stamp = new Date(`${value}T00:00:00Z`);
    if (Number.isFinite(+stamp) && stamp.toISOString().slice(0, 10) === value)
      return "";
  }
  return "Enter a real date in YYYY-MM-DD form.";
};

const durationUnits = {
  d: [86_400_000_000_000n, "day"],
  h: [3_600_000_000_000n, "hour"],
  m: [60_000_000_000n, "minute"],
  s: [1_000_000_000n, "second"],
  ms: [1_000_000n, "millisecond"],
  us: [1_000n, "microsecond"],
  µs: [1_000n, "microsecond"],
  μs: [1_000n, "microsecond"],
  ns: [1n, "nanosecond"],
};

/** Parse the same duration syntax used for workspace ask rules. */
export function policyDuration(value) {
  if (typeof value !== "string") return null;
  const raw = value.replace(/^\+/, "");
  const parts = /^\d+d$/.test(raw)
    ? [[raw, raw.slice(0, -1), "d"]]
    : [...raw.matchAll(/(\d+(?:\.\d*)?|\.\d+)(h|ms|m|s|us|µs|μs|ns)/g)];
  if (parts.map(([part]) => part).join("") !== raw) return null;
  let nanoseconds = 0n;
  const units = parts.map(([, rawAmount, unit]) => {
    const [scale, label] = durationUnits[unit];
    const [whole, fraction = ""] = rawAmount.split(".");
    nanoseconds +=
      (BigInt(whole + fraction) * scale) / 10n ** BigInt(fraction.length);
    return { amount: Number(rawAmount), label };
  });
  return nanoseconds > 0n && nanoseconds <= 365n * durationUnits.d[0]
    ? { nanoseconds, units }
    : null;
}

function duration(value) {
  return value === "" || policyDuration(value)
    ? ""
    : "Enter a positive duration up to 365 days, such as 48h or 7d.";
}

const codeMap = (validate) =>
  Object.fromEntries(CODES.map((code) => [code, validate]));
const ruleFields = {
  schema: oneOf(1),
  ask: {
    require: distinct("topic", "by", "default", "recommendation"),
    approval_topics: entries(
      (value) => /^[a-z0-9][a-z0-9-]{0,63}$/.test(value),
      "topic names using lowercase letters, digits or hyphens",
    ),
    review_link: {
      required_for: oneOf("none", "approval", "all"),
      accept_kinds: distinct(
        "pr",
        "preview",
        "screenshot",
        "card",
        "doc",
        "link",
      ),
    },
    max_words: range(0, 10_000),
    max_title_chars: range(0, 160),
    max_alternatives: range(0, 5),
    default_after: duration,
    max_by: duration,
    tone: oneOf("", "plain", "terse", "detailed"),
    provenance: oneOf("", "off", "require"),
    batching: {
      min_group: range(0, 64),
      group_by: distinct("by", "topic", "title_key", "subject"),
      level: oneOf("", ...LEVELS),
    },
  },
  lint: {
    mode: oneOf(...LEVELS),
    quality: oneOf("", ...LEVELS),
    hook: {
      url: (value) =>
        value === "" ||
        (typeof value === "string" &&
          value.startsWith("https://") &&
          value.length <= 200)
          ? ""
          : "Enter an https URL of at most 200 characters.",
      mode: oneOf("", ...LEVELS),
      timeout_ms: (value) =>
        value === "" ||
        (Number.isInteger(value) && value >= 100 && value <= 3000)
          ? ""
          : "Enter a whole number from 100 to 3000.",
    },
    enforce_after: date,
    rules: codeMap(oneOf(...LEVELS)),
    waivable: codeMap(boolean),
    exempt_requesters: entries(
      (value) =>
        value.length &&
        !/[ \r\n\t]/.test(value) &&
        new TextEncoder().encode(value).length <= 96,
      "actor handles or IDs",
    ),
  },
  rulings: {
    auto_resolve: oneOf("off", "tell", "answer_reversible"),
    max_history_share: range(0, 1, false),
    min_agreement: range(0, 1, false),
    max_active_matchers: range(1, 200),
  },
  learning: { agents_may_propose: boolean },
  routing: {
    ops_agent: (value) =>
      typeof value === "string" && value.length <= 200 && !/[\s]/.test(value)
        ? ""
        : "Enter an actor id with no spaces.",
  },
};

function validateFields(value, fields, path = "") {
  if (!isObject(value))
    return path
      ? `${path} must be an object.`
      : "The rules must be one JSON object.";
  for (const [name, child] of Object.entries(value)) {
    const key = path ? `${path}.${name}` : name;
    if (!Object.hasOwn(fields, name)) return `${key} isn’t a policy setting.`;
    const field = fields[name];
    const error =
      typeof field === "function"
        ? field(child)
        : validateFields(child, field, key);
    if (error) return typeof field === "function" ? `${key}. ${error}` : error;
  }
  return "";
}

export function rulesProblem(rules) {
  const error = validateFields(rules, ruleFields);
  if (error) return error;
  return new TextEncoder().encode(JSON.stringify(rules)).length > 16 * 1024
    ? "Keep the rules under 16 KB."
    : "";
}

/** Parse the Advanced box. `error` is plain and names the first problem. */
export function parseRules(source) {
  let rules;
  try {
    rules = JSON.parse(String(source ?? ""));
  } catch {
    return {
      rules: null,
      error: "This isn’t valid JSON. Check quotes, brackets and commas.",
    };
  }
  const error = rulesProblem(rules);
  return { rules: error ? null : rules, error };
}

export const rulesText = (rules) => JSON.stringify(rules ?? {}, null, 2);

/** Key order never makes two rule sets differ. */
export function stableJson(value) {
  if (Array.isArray(value)) return `[${value.map(stableJson).join(",")}]`;
  if (value && typeof value === "object")
    return `{${Object.keys(value)
      .sort()
      .map((key) => `${JSON.stringify(key)}:${stableJson(value[key])}`)
      .join(",")}}`;
  return JSON.stringify(value ?? null);
}

/* ---------- Comparing with what core stores ---------- */

/** Core's built-in rules: what it fills in for anything a version omits. */
const CORE_DEFAULTS = {
  schema: 1,
  ask: { review_link: { required_for: "approval" }, batching: {} },
  lint: { mode: "off" },
  rulings: {
    auto_resolve: "off",
    max_history_share: 0.25,
    min_agreement: 0.8,
    max_active_matchers: 200,
  },
  learning: { agents_may_propose: true },
};

/** Fields core drops when they are empty, zero or blank. */
const OMIT_EMPTY = [
  "ask.require",
  "ask.approval_topics",
  "ask.review_link.accept_kinds",
  "ask.max_title_chars",
  "ask.max_words",
  "ask.max_alternatives",
  "ask.default_after",
  "ask.max_by",
  "ask.tone",
  "ask.provenance",
  "ask.batching.min_group",
  "ask.batching.group_by",
  "ask.batching.level",
  "lint.quality",
  "lint.hook",
  "lint.hook.url",
  "lint.hook.mode",
  "lint.hook.timeout_ms",
  "lint.enforce_after",
  "lint.rules",
  "lint.waivable",
  "lint.exempt_requesters",
  "routing.ops_agent",
  "routing",
];

function overlay(base, value) {
  if (!isObject(base) || !isObject(value)) return clone(value);
  const out = clone(base);
  for (const [key, next] of Object.entries(value))
    out[key] = key in out ? overlay(out[key], next) : clone(next);
  return out;
}

const blank = (value) =>
  value === "" ||
  value === 0 ||
  value == null ||
  (Array.isArray(value) && !value.length) ||
  (isObject(value) && !Object.keys(value).length);

/**
 * Rules as core will store them: its defaults filled in, empty optional
 * fields dropped. Two rule sets that core stores the same compare equal.
 */
export function normalizeRules(rules) {
  const out = overlay(CORE_DEFAULTS, isObject(rules) ? rules : {});
  for (const path of OMIT_EMPTY) {
    const keys = path.split(".");
    const parent = keys.slice(0, -1).reduce((node, key) => node?.[key], out);
    const last = keys.at(-1);
    if (isObject(parent) && last in parent && blank(parent[last]))
      delete parent[last];
  }
  return out;
}

export const sameRules = (a, b) =>
  stableJson(normalizeRules(a)) === stableJson(normalizeRules(b));

/* ---------- Drafts ---------- */

/**
 * The editable copy of a version. `origin` remembers what it started as, so
 * an untouched copy can follow a newer version without asking anyone.
 */
export function draftFromPolicy(active) {
  const rules = clone(active?.rules ?? { schema: 1 });
  const notes = String(active?.notes_md ?? "");
  return {
    base_version: count(active?.version),
    rules,
    rules_text: rulesText(rules),
    notes_md: notes,
    change_note: "",
    origin: { rules: stableJson(rules), notes_md: notes },
  };
}

/** The reader typed or changed something since the copy was made. */
export function draftEdited(draft) {
  if (!draft) return false;
  if (!draft.origin) return true;
  return (
    draft.notes_md !== draft.origin.notes_md ||
    stableJson(draft.rules) !== draft.origin.rules ||
    draft.rules_text !== rulesText(draft.rules) ||
    text(draft.change_note) !== ""
  );
}

export function draftDirty(draft, active) {
  if (!draft || !active) return false;
  return (
    draft.notes_md !== String(active.notes_md ?? "") ||
    !sameRules(draft.rules, active.rules) ||
    draft.rules_text !== rulesText(draft.rules)
  );
}

/** `PUT /ask-policy` body. Throws when the Advanced box doesn't parse. */
export function editBody(draft) {
  const parsed = parseRules(draft.rules_text);
  if (parsed.error) throw new Error(parsed.error);
  return {
    base_version: count(draft.base_version),
    rules: parsed.rules,
    notes_md: String(draft.notes_md ?? ""),
    ...(text(draft.change_note)
      ? { change_note: text(draft.change_note) }
      : {}),
  };
}
