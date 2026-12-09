/**
 * A short, readable stand-in for an identifier that resolved to no name:
 * `agent_6400c2d2-…` reads as "agent 6400c2d2". The full id stays available
 * behind a copy affordance; it is never the label.
 *
 * @param {unknown} value
 */
export function shortIdLabel(value) {
  const raw = String(value ?? "")
    .trim()
    .replace(/^actor:/, "");
  if (!raw) return "";
  const match = raw.match(
    /^([a-z]+)[_-]?([0-9a-f]{8})(?:-?[0-9a-f]{4}){3}-?[0-9a-f]{12}$/i,
  );
  if (match) return `${match[1].toLowerCase()} ${match[2].toLowerCase()}`;
  const hex = raw.match(/^([0-9a-f]{8})(?:-?[0-9a-f]{4}){3}-?[0-9a-f]{12}$/i);
  if (hex) return `id ${hex[1].toLowerCase()}`;
  return raw.length > 28 ? `${raw.slice(0, 24)}…` : raw;
}
