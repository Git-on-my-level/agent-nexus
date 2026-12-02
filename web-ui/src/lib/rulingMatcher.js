/**
 * A ruling's matcher, read aloud. Core stores a matcher as structured
 * predicates (and an optional RE2 pattern that narrows them); a reader sees
 * one sentence: "When codex or hermes asks about workflow-edit in a
 * BasedHardware/* repo, remind them of this ruling."
 *
 * Pure: nothing here decides anything. Core evaluates matchers; this only
 * says what a stored one covers, what its frozen preview counted and whether
 * the workspace policy lets it go live.
 */

const text = (value) => String(value ?? "").trim();

/** "a", "a or b", "a, b or c". */
export function orList(values) {
  const items = values.map(text).filter(Boolean);
  if (items.length < 2) return items[0] ?? "";
  return `${items.slice(0, -1).join(", ")} or ${items.at(-1)}`;
}

const values = (predicate) =>
  (Array.isArray(predicate?.value) ? predicate.value : [predicate?.value])
    .map((value) => (typeof value === "string" ? value : String(value ?? "")))
    .filter(Boolean);

const LINK_KINDS = {
  pr: "pull request",
  preview: "preview",
  screenshot: "screenshot",
  doc: "doc",
  card: "card",
  link: "link",
};

const article = (word) => (/^[aeiou]/i.test(word) ? "an" : "a");

/**
 * A pattern that is only a list of words ("(?i)\b(publish|release)\b")
 * reads as those words; anything else is quoted as written.
 */
function patternWords(regex) {
  const body = text(regex)
    .replace(/^\(\?[ism]+\)/, "")
    .replace(/^\\b/, "")
    .replace(/\\b$/, "")
    .replace(/^\((?:\?:)?(.*)\)$/, "$1");
  return /^[\w -]+(?:\|[\w -]+)*$/.test(body) ? body.split("|") : null;
}

const REGEX_FIELDS = {
  title: "the title",
  action: "the recommended action",
  text: "the text",
};

function regexClause(matcher) {
  const regex = text(matcher?.regex);
  if (!regex) return "";
  const where = REGEX_FIELDS[matcher.regex_field] ?? REGEX_FIELDS.title;
  const words = patternWords(regex);
  return words
    ? `${where} mentions ${orList(words)}`
    : `${where} matches the pattern “${regex}”`;
}

/** One predicate as a phrase after "asks", or "" for the requester. */
function predicatePhrase(predicate) {
  const field = text(predicate?.field);
  const op = text(predicate?.op);
  const list = values(predicate);
  const any = orList(list);
  switch (field) {
    case "by":
      return "";
    case "topic":
      return op === "prefix"
        ? `about a topic starting with ${any}`
        : `about ${any}`;
    case "repo":
      return op === "glob" ? `in a ${any} repo` : `in ${any}`;
    case "resource_kind": {
      const kind = LINK_KINDS[list[0]] ?? any;
      return `with ${article(kind)} ${kind} link`;
    }
    case "kind":
      return `marked as ${article(any)} ${any}`;
    case "subject.type":
      return `on ${article(any)} ${any}`;
    case "stakes.irreversible":
      return predicate.value === true
        ? "that can’t be undone"
        : "that can be undone";
    case "proposals":
      return `offering “${list[0] ?? ""}”`;
    case "title_key":
      return `titled like “${any}”`;
    default: {
      const facet = field.startsWith("facets.") ? field.slice(7) : field;
      return `with ${facet} ${op === "in" ? "one of" : "set to"} ${any}`;
    }
  }
}

/** What the ruling does to a matching ask, as the end of the sentence. */
export function effectClause(matcher, { asker = "them" } = {}) {
  switch (text(matcher?.effect) || "surface") {
    case "tell":
      return "turn the ask into an FYI for you instead of a decision";
    case "answer":
      return `answer “${text(matcher.answer)}” for you`;
    default:
      return `remind ${asker} that this ruling already covers it`;
  }
}

/** "When codex or hermes asks about workflow-edit …, remind them …." */
export function matcherSentence(matcher) {
  const predicates = Array.isArray(matcher?.predicates)
    ? matcher.predicates
    : [];
  if (!predicates.length) return "";
  const who = predicates
    .filter((predicate) => predicate?.field === "by")
    .flatMap(values);
  const phrases = predicates.map(predicatePhrase).filter(Boolean);
  const regex = regexClause(matcher);
  const subject = who.length ? orList(who) : "anyone";
  const asks = ["When", subject, "asks", ...phrases].join(" ");
  const narrowed = regex ? `${asks} and ${regex}` : asks;
  const asker = who.length === 1 ? who[0] : "them";
  return `${narrowed}, ${effectClause(matcher, { asker })}.`;
}

export const EFFECT_LABELS = {
  surface: "Reminds the asker",
  tell: "Turns into an FYI",
  answer: "Answers for you",
};

export function effectLabel(matcher) {
  const effect = text(matcher?.effect) || "surface";
  return Object.hasOwn(EFFECT_LABELS, effect)
    ? EFFECT_LABELS[effect]
    : "Effect unavailable";
}

/** Shadow until a person turns it on. */
export const isShadow = (matcher) => text(matcher?.mode || "shadow") !== "live";

/** Effects that act without the reader. Only a person can confirm them. */
export const actsForYou = (matcher) =>
  ["tell", "answer"].includes(text(matcher?.effect));

/**
 * Whether the workspace policy lets this matcher go live, and why not. Core
 * refuses a live tell unless `rulings.auto_resolve` is tell or
 * answer_reversible, and a live answer unless it is answer_reversible.
 */
export function liveAllowed(matcher, rules, now = Date.now()) {
  const effect = text(matcher?.effect) || "surface";
  if (!Object.hasOwn(EFFECT_LABELS, effect))
    return { ok: false, reason: "This matcher’s effect is unavailable." };
  const expiresAt = Date.parse(matcher?.expires_at);
  if (expiresAt <= now)
    return {
      ok: false,
      reason:
        "This matcher has expired. Propose a new ruling with a fresh expiry.",
    };
  if (
    (effect !== "surface" || matcher?.expires_at) &&
    !Number.isFinite(expiresAt)
  )
    return {
      ok: false,
      reason: "This matcher needs a valid expiry to go live.",
    };
  const auto = text(rules?.rulings?.auto_resolve) || "off";
  if (effect === "tell" && auto === "off")
    return {
      ok: false,
      needsPolicy: true,
      reason:
        "Your preferences don’t allow rulings to turn asks into FYIs yet.",
    };
  if (effect === "answer" && auto !== "answer_reversible")
    return {
      ok: false,
      needsPolicy: true,
      reason: "Your preferences don’t allow rulings to answer for you yet.",
    };
  return { ok: true, reason: "" };
}

const percent = (share) => {
  const value = Number(share);
  if (!Number.isFinite(value)) return "";
  const rounded = Math.round(value * 100);
  return rounded === 0 && value > 0 ? "under 1%" : `${rounded}%`;
};

function windowText(window) {
  const match = /^(\d+)d$/.exec(text(window));
  if (!match) return text(window);
  return match[1] === "1" ? "1 day" : `${match[1]} days`;
}

const OUTCOME_ORDER = ["answered", "skipped", "expired", "withdrawn"];

/**
 * The frozen history preview as plain lines:
 * `headline` "Matched 12 of the last 212 asks (6%) over 90 days."
 * `outcomes` "5 answered, 7 skipped"
 * `agreement` for an answer matcher, how often the answer was the same
 * `openNow` the open asks it would affect right now
 * `examples` up to five matched titles
 */
export function previewSummary(preview) {
  if (!preview || typeof preview !== "object") return null;
  const scanned = Math.max(0, Math.trunc(Number(preview.scanned) || 0));
  const matched = Math.max(0, Math.trunc(Number(preview.matched) || 0));
  const over = windowText(preview.window);
  const share = percent(preview.share ?? (scanned ? matched / scanned : 0));
  const headline = scanned
    ? `Matched ${matched} of the last ${scanned} asks${share ? ` (${share})` : ""}${over ? ` over ${over}` : ""}.`
    : "No recent asks to compare against.";
  const counts = Object.entries(preview.by_outcome ?? {})
    .map(([outcome, count]) => [outcome, Math.trunc(Number(count) || 0)])
    .filter(([, count]) => count > 0)
    .sort(
      ([a], [b]) =>
        (OUTCOME_ORDER.indexOf(a) + 1 || 99) -
        (OUTCOME_ORDER.indexOf(b) + 1 || 99),
    );
  const agreement =
    preview.answer_agreement == null
      ? ""
      : `This answer matches ${percent(preview.answer_agreement)} of past answers.`;
  const open = Math.max(0, Math.trunc(Number(preview.open_now) || 0));
  return {
    headline,
    outcomes: counts
      .map(([outcome, count]) => `${count} ${outcome}`)
      .join(", "),
    agreement,
    openNow:
      open === 0
        ? "No open asks would be affected right now."
        : open === 1
          ? "1 open ask would be affected right now."
          : `${open} open asks would be affected right now.`,
    examples: (Array.isArray(preview.examples) ? preview.examples : [])
      .map(text)
      .filter(Boolean)
      .slice(0, 5),
  };
}
