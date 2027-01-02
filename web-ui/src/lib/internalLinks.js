// Same-origin ANX destinations. Keep INTERNAL_PATH identical to
// internalPathPattern in contracts/visualreport/internal_links.go.
// contracts/fixtures/visual-reports/internal-links.json checks both.
const INTERNAL_PATH =
  /^(?:\/hosted\/o\/|(?:\/hosted\/inbox|\/hosted\/dashboards|\/inbox|\/dashboards)(?:[/?#]|$))[\x21-\x7e]*$/;

/**
 * A relative path to an ANX inbox or dashboard, or "" when it is anything
 * else. Browsers treat %2e as a dot segment, so encoded dots are rejected too.
 */
export function safeInternalPath(value) {
  return typeof value === "string" &&
    value.length <= 2048 &&
    INTERNAL_PATH.test(value) &&
    !/\/\/|\.\.|\\|%2e|%(?![0-9a-f]{2})/i.test(value)
    ? value
    : "";
}

/** Whether a safe internal path opens one inbox thread. */
export function isInboxThreadPath(path) {
  const [pathname, query = ""] = path.split("#")[0].split(/\?(.*)/s);
  if (/^\/hosted\/inbox\/?$/.test(pathname))
    return Boolean(new URLSearchParams(query).get("open"));
  return /^\/hosted\/o\/.+\/inbox\/[^/]/.test(pathname);
}

/**
 * Anchor attributes for a safe internal path, or null. Internal links open in
 * the same tab. A hosted shell can intercept the marked inbox links.
 */
export function internalLinkAttributes(value) {
  const href = safeInternalPath(value);
  if (!href) return null;
  return {
    href,
    "data-anx-internal-link": "true",
    ...(isInboxThreadPath(href) && { "data-anx-inbox-link": "true" }),
  };
}
