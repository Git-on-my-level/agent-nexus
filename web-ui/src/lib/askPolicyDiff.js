/**
 * The ask policy read aloud, and what a proposed version changes.
 *
 * `ruleSentences(rules)` is one sentence per rule that applies, keyed so two
 * versions line up. `rulesDiff(before, after)` pairs them: added, removed or
 * changed, each marked when it loosens what agents must do (the same
 * questions core asks when it computes `relaxes`; core's flag stays
 * authoritative). `notesDiff` is a line diff of the prose notes.
 */

import { policyDuration } from "$lib/askPolicy.js";
import { formatUtcDay } from "$lib/time/format.js";

const text = (value) => String(value ?? "").trim();
const list = (value) => (Array.isArray(value) ? value.map(text) : []);
const count = (value) => Math.max(0, Math.trunc(Number(value) || 0));
const LEVELS = ["off", "warn", "enforce"];
const rank = (level) => Math.max(0, LEVELS.indexOf(level));

/** "a", "a and b", "a, b and c". */
function andList(values) {
  if (values.length < 2) return values[0] ?? "";
  return `${values.slice(0, -1).join(", ")} and ${values.at(-1)}`;
}

/** A policy date ("2026-12-22") as "Dec 22, 2026". */
export function policyDay(date) {
  const at = Date.parse(`${date}T00:00:00Z`);
  if (!Number.isFinite(at)) return date;
  return formatUtcDay(at, { year: true });
}

function span(raw) {
  const duration = policyDuration(raw);
  if (!duration) return text(raw);
  return andList(
    duration.units.map(
      ({ amount, label }) => `${amount} ${label}${amount === 1 ? "" : "s"}`,
    ),
  );
}

const elapsed = (raw) => policyDuration(raw)?.nanoseconds ?? 0n;

const REQUIRED = {
  topic: "a topic",
  by: "a deadline",
  default: "a default answer",
  recommendation: "a recommendation",
};

const LINK_KINDS = {
  pr: "pull requests",
  preview: "previews",
  screenshot: "screenshots",
  card: "cards",
  doc: "docs",
  link: "any link",
};

/** What a per-rule level is about, as the subject of a sentence. */
export const RULE_SUBJECTS = {
  missing_topic: "Asks without a topic",
  missing_by: "Asks without a deadline",
  by_too_far: "Deadlines past the limit",
  missing_default: "Asks without a default answer",
  missing_recommendation: "Asks without a recommendation",
  review_link_required: "Approvals without a link",
  title_too_long: "Long titles",
  too_long: "Asks over the word limit",
  pointer_only: "Asks that only point elsewhere",
  named_pr_without_link: "Pull requests named without a link",
  too_many_alternatives: "Asks with too many options",
  possible_duplicate: "Repeat asks",
  duplicate_other_requester: "Asks another agent already filed",
  recently_skipped: "Asks like ones you skipped",
  already_ruled: "Asks a ruling already covers",
  batchable: "Asks that could be grouped",
};

const BATCH_FIELDS = {
  title_key: "similar wording in the title",
  topic: "the same topic",
  subject: "the same subject",
};

const alwaysInformational = (code) =>
  code === "recently_skipped" || code === "duplicate_other_requester";

const LEVEL_VERBS = {
  enforce: "are sent back",
  warn: "get a warning",
  off: "aren’t checked",
};

const raised = (before, after) => before > 0 && (after === 0 || after > before);
const removed = (before, after) => before.some((v) => !after.includes(v));

/**
 * One row per rule: `read` pulls its value, `say` words it (null to skip)
 * and `loosens` says whether moving from one value to the other relaxes it.
 */
const RULES = [
  {
    key: "strictness",
    read: (r) => (LEVELS.includes(r?.lint?.mode) ? r.lint.mode : "off"),
    say: (mode) =>
      ({
        off: "Nothing is checked unless a rule below says so.",
        warn: "Agents are warned about problems; the ask still reaches you.",
        enforce: "Asks with problems are sent back to the agent to fix.",
      })[mode],
    loosens: (a, b) => rank(b) < rank(a),
  },
  {
    key: "enforce_after",
    read: (r) => text(r?.lint?.enforce_after),
    say: (date) =>
      date ? `Nothing is sent back before ${policyDay(date)}.` : null,
    loosens: (a, b) => b > a,
  },
  {
    key: "require",
    read: (r) => list(r?.ask?.require),
    say: (fields) =>
      fields.length
        ? `Every ask needs ${andList(fields.map((f) => REQUIRED[f] ?? f))}.`
        : null,
    loosens: removed,
  },
  {
    key: "approval_topics",
    read: (r) => list(r?.ask?.approval_topics),
    say: (topics) =>
      topics.length
        ? `These topics are approvals: ${topics.join(", ")}.`
        : null,
    loosens: removed,
  },
  {
    key: "review_link",
    read: (r) => text(r?.ask?.review_link?.required_for) || "approval",
    say: (rule) =>
      ({
        none: "Review links are never required.",
        approval: "Approvals need a link to what you’d approve.",
        all: "Every ask needs a review link.",
      })[rule] ?? null,
    loosens: (a, b) =>
      ["none", "approval", "all"].indexOf(b) <
      ["none", "approval", "all"].indexOf(a),
  },
  {
    key: "accept_kinds",
    read: (r) => list(r?.ask?.review_link?.accept_kinds),
    say: (kinds) =>
      kinds.length
        ? `Only ${andList(kinds.map((k) => LINK_KINDS[k] ?? k))} count as review links.`
        : null,
    loosens: (a, b) => a.length > 0 && (b.length === 0 || removed(b, a)),
  },
  {
    key: "max_title_chars",
    read: (r) => count(r?.ask?.max_title_chars),
    say: (n) => (n ? `Titles stay under ${n} characters.` : null),
    loosens: raised,
  },
  {
    key: "max_words",
    read: (r) => count(r?.ask?.max_words),
    say: (n) => (n ? `Asks stay under ${n} words.` : null),
    loosens: raised,
  },
  {
    key: "max_alternatives",
    read: (r) => count(r?.ask?.max_alternatives),
    say: (n) => (n ? `At most ${n} options per ask.` : null),
    loosens: raised,
  },
  {
    key: "default_after",
    read: (r) => text(r?.ask?.default_after),
    say: (raw) =>
      raw ? `Without a deadline, agents suggest ${span(raw)}.` : null,
    loosens: (a, b) => elapsed(b) > elapsed(a),
  },
  {
    key: "max_by",
    read: (r) => text(r?.ask?.max_by),
    say: (raw) => (raw ? `No deadline more than ${span(raw)} out.` : null),
    loosens: (a, b) => {
      const before = elapsed(a);
      const after = elapsed(b);
      return before > 0n && (after === 0n || after > before);
    },
  },
  {
    key: "tone",
    read: (r) => text(r?.ask?.tone),
    say: (tone) => (tone ? `Write in a ${tone} tone.` : null),
    loosens: () => false,
  },
  {
    key: "batching",
    read: (r) => count(r?.ask?.batching?.min_group),
    say: (n) =>
      n ? `${n} or more related asks should come as one batch.` : null,
    loosens: raised,
  },
  {
    key: "batching_group_by",
    read: (r) => list(r?.ask?.batching?.group_by),
    say: (fields) =>
      fields.length
        ? `Group asks by ${andList(fields.map((field) => BATCH_FIELDS[field] ?? field))}.`
        : null,
    loosens: (a, b) =>
      a.length !== b.length || a.some((field, index) => field !== b[index]),
  },
  {
    key: "batching_level",
    read: (r) => text(r?.ask?.batching?.level),
    say: (level) =>
      ({
        "": "Batch suggestions follow the general strictness setting.",
        off: "Agents get no batch suggestions.",
        warn: "Agents get a batch suggestion when asks could be grouped.",
        enforce:
          "Check for batches at the highest strictness. Suggestions still let asks through.",
      })[level],
    loosens: (a, b, before, after) =>
      (a === "" && b === "off") ||
      rank(b || after?.lint?.mode) < rank(a || before?.lint?.mode),
  },
  {
    key: "waivable",
    read: (r) =>
      Object.keys(RULE_SUBJECTS).flatMap((code) => {
        const value = r?.lint?.waivable?.[code];
        return typeof value === "boolean" ? [[code, value]] : [];
      }),
    say: (waivers) =>
      waivers.length
        ? waivers
            .map(
              ([code, allowed]) =>
                `${RULE_SUBJECTS[code]}: ${allowed ? "agents can waive this check" : "agents can’t waive this check"}.`,
            )
            .join(" ")
        : null,
    loosens: (a, b) => {
      const remaining = new Map(b);
      return a.some(
        ([code, allowed]) =>
          !allowed &&
          !alwaysInformational(code) &&
          remaining.get(code) !== false,
      );
    },
  },
  {
    key: "exempt_requesters",
    read: (r) => list(r?.lint?.exempt_requesters),
    say: (who) => (who.length ? `Never checked: ${who.join(", ")}.` : null),
    loosens: (a, b) => removed(b, a),
  },
  {
    key: "auto_resolve",
    read: (r) => text(r?.rulings?.auto_resolve) || "off",
    say: (mode) =>
      ({
        off: "Rulings can only remind agents; they never act for you.",
        tell: "Live rulings can turn matching asks into FYIs.",
        answer_reversible:
          "Live rulings can answer reversible asks for you and tell you.",
      })[mode] ?? null,
    loosens: (a, b) =>
      ["off", "tell", "answer_reversible"].indexOf(b) >
      ["off", "tell", "answer_reversible"].indexOf(a),
  },
  {
    key: "max_history_share",
    read: (r) => Number(r?.rulings?.max_history_share ?? 0.25),
    say: (share) =>
      `A ruling may cover at most ${Math.round(share * 100)}% of recent asks.`,
    loosens: (a, b) => b > a,
  },
  {
    key: "min_agreement",
    read: (r) => Number(r?.rulings?.min_agreement ?? 0.8),
    say: (share) =>
      `A ruling that answers needs ${Math.round(share * 100)}% agreement with your past answers.`,
    loosens: (a, b) => b < a,
  },
  {
    key: "max_active_matchers",
    read: (r) => count(r?.rulings?.max_active_matchers ?? 200),
    say: (n) =>
      `At most ${n} ${n === 1 ? "ruling can" : "rulings can"} match asks at once.`,
    loosens: (a, b) => b > a,
  },
  {
    key: "agents_may_propose",
    read: (r) => r?.learning?.agents_may_propose !== false,
    say: (yes) =>
      yes
        ? "Agents may propose changes here for you to review."
        : "Agents can’t propose changes.",
    loosens: () => false,
  },
];

function levelRules(rules) {
  return Object.entries(rules?.lint?.rules ?? {})
    .filter(([code]) => RULE_SUBJECTS[code] && code !== "recently_skipped")
    .map(([code, level]) => ({
      key: `level:${code}`,
      code,
      value: LEVELS.includes(level) ? level : "warn",
    }));
}

/** One plain sentence per rule in effect: `[{ key, text }]`. */
export function ruleSentences(rules) {
  const rows = [];
  for (const rule of RULES) {
    const said = rule.say(rule.read(rules));
    if (said) rows.push({ key: rule.key, text: said });
  }
  for (const { key, code, value } of levelRules(rules)) {
    const action =
      alwaysInformational(code) && value !== "off"
        ? "get a note"
        : LEVEL_VERBS[value];
    rows.push({ key, text: `${RULE_SUBJECTS[code]} ${action}.` });
  }
  return rows;
}

/** Effective level for a code, as core reads it in the far future. */
const levelFor = (rules, code) =>
  rank(rules?.lint?.rules?.[code] ?? rules?.lint?.mode ?? "off");

/**
 * What changes between two versions, in rule order:
 * `[{ key, kind: "added"|"removed"|"changed", before, after, loosens }]`.
 */
export function rulesDiff(before, after) {
  const was = new Map(ruleSentences(before).map((row) => [row.key, row.text]));
  const now = new Map(ruleSentences(after).map((row) => [row.key, row.text]));
  const keys = [...new Set([...now.keys(), ...was.keys()])];
  const rows = [];
  for (const key of keys) {
    const a = was.get(key) ?? "";
    const b = now.get(key) ?? "";
    if (a === b) continue;
    const rule = RULES.find((row) => row.key === key);
    const code = key.startsWith("level:") ? key.slice(6) : "";
    const loosens = rule
      ? rule.loosens(rule.read(before), rule.read(after), before, after)
      : !alwaysInformational(code) &&
        levelFor(after, code) < levelFor(before, code);
    rows.push({
      key,
      kind: !a ? "added" : !b ? "removed" : "changed",
      before: a,
      after: b,
      loosens: Boolean(loosens),
    });
  }
  return rows;
}

/**
 * Line diff of the notes: `[{ type: "same"|"add"|"del", text }]`. Notes are
 * capped at 8,000 characters, so the LCS table stays small; past 400 lines
 * either side it shows the whole old and new text.
 */
export function notesDiff(before, after) {
  const a = String(before ?? "").split("\n");
  const b = String(after ?? "").split("\n");
  if (before === after) return a.map((line) => ({ type: "same", text: line }));
  if (a.length > 400 || b.length > 400)
    return [
      ...a.map((line) => ({ type: "del", text: line })),
      ...b.map((line) => ({ type: "add", text: line })),
    ];
  const table = Array.from({ length: a.length + 1 }, () =>
    new Array(b.length + 1).fill(0),
  );
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--)
      table[i][j] =
        a[i] === b[j]
          ? table[i + 1][j + 1] + 1
          : Math.max(table[i + 1][j], table[i][j + 1]);
  const out = [];
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      out.push({ type: "same", text: a[i] });
      i++;
      j++;
    } else if (table[i + 1][j] >= table[i][j + 1])
      out.push({ type: "del", text: a[i++] });
    else out.push({ type: "add", text: b[j++] });
  }
  while (i < a.length) out.push({ type: "del", text: a[i++] });
  while (j < b.length) out.push({ type: "add", text: b[j++] });
  return out;
}

/** True when the notes diff has any change at all. */
export const notesChanged = (rows) => rows.some((row) => row.type !== "same");
