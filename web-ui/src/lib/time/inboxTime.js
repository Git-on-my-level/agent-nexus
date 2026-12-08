/**
 * Threaded Inbox time labels. Display formatting lives under src/lib/time
 * (see timeFormatOwnership.test.js); the Inbox model only picks which label.
 */
const MIN = 60_000;
const DAY = 24 * 60 * MIN;

/** @param {unknown} value */
function toMs(value) {
  const t = Date.parse(String(value ?? "").trim());
  return Number.isFinite(t) ? t : NaN;
}

/** "9:12 AM" in the reader's locale. */
export function clockLabel(ms) {
  return new Date(ms).toLocaleTimeString(undefined, {
    hour: "numeric",
    minute: "2-digit",
  });
}

/** "Dec 4". */
export function shortDateLabel(ms) {
  return new Date(ms).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
  });
}

/** "Thu" (short) or "Thursday" (long). */
export function weekdayLabel(ms, width = "short") {
  return new Date(ms).toLocaleDateString(undefined, { weekday: width });
}

/** Compact list time: now, 5m, 3h, Yesterday, Dec 4. */
export function listTime(iso, now = Date.now()) {
  const t = toMs(iso);
  if (!Number.isFinite(t)) return "";
  const m = Math.floor((now - t) / MIN);
  if (m < 1) return "now";
  if (m < 60) return `${m}m`;
  if (m < 60 * 24) return `${Math.floor(m / 60)}h`;
  if (m < 60 * 48) return "Yesterday";
  return shortDateLabel(t);
}

/** Byline time: "9:12 AM" today, "Mon 9:12 AM" this week, "Dec 4" earlier. */
export function bylineTime(iso, now = Date.now()) {
  const t = toMs(iso);
  if (!Number.isFinite(t)) return "";
  if (new Date(now).toDateString() === new Date(t).toDateString())
    return clockLabel(t);
  if (now - t < 6 * DAY) return `${weekdayLabel(t)} ${clockLabel(t)}`;
  return shortDateLabel(t);
}

/** A future instant: "Thu 12:00 PM" within the week, else "Dec 18". */
export function upcomingLabel(ms, now = Date.now()) {
  return ms - now < 6 * DAY
    ? `${weekdayLabel(ms)} ${clockLabel(ms)}`
    : shortDateLabel(ms);
}
