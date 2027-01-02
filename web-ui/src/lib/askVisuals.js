import { internalLinkAttributes } from "./internalLinks.js";
import { snapshotStatus } from "./reportSources.js";
import { validateSnapshotReport } from "./visualReports.js";

const MAX_LINKS = 6;
const MAX_VISUALS = 4;
const SLUG = /^[a-z0-9][a-z0-9._-]{0,79}$/;
const text = (value) => (typeof value === "string" ? value.trim() : "");
const list = (value) => (Array.isArray(value) ? value : []);

function defaultDashboardHref({ workspace, slug, entity, panel_id }) {
  return (
    `/hosted/dashboards/${encodeURIComponent(workspace)}/${encodeURIComponent(slug)}` +
    (entity ? `?${new URLSearchParams({ entity })}` : "") +
    (panel_id ? `#${encodeURIComponent(panel_id)}` : "")
  );
}

/**
 * The dashboards an ask points at, as `{ key, label, title, attributes }`.
 * `resolve` is the host's `links.dashboard`. It gets the link with its
 * workspace filled in and returns a same-origin path or an http(s) URL. Any
 * other result leaves a chip without a destination.
 *
 * @param {any} entry
 * @param {{ workspace?: string, resolve?: ((link: object) => string) | null }} [options]
 */
export function dashboardLinks(entry, { workspace = "", resolve } = {}) {
  return list(entry?.dashboard_links)
    .slice(0, MAX_LINKS)
    .filter((raw) => SLUG.test(text(raw?.slug)))
    .map((raw, index) => {
      const link = {
        workspace: text(raw.workspace) || workspace,
        slug: text(raw.slug),
        label: text(raw.label),
        panel_id: text(raw.panel_id),
        entity: text(raw.entity),
      };
      const href =
        typeof resolve === "function"
          ? resolve(link)
          : link.workspace && defaultDashboardHref(link);
      const safe =
        typeof href === "string" && /^(?:https?:\/\/|\/(?![/\\]))/i.test(href);
      return {
        key: index,
        label: link.label || link.slug,
        title: [link.slug, link.entity].filter(Boolean).join(" · "),
        attributes: safe ? (internalLinkAttributes(href) ?? { href }) : null,
      };
    });
}

/**
 * Embedded panels ready for DataPanel. The server validates them too, but a
 * host can sit in front of another server, so each one is checked with the
 * same rules as a dashboard before it is drawn. Fill the same defaults as
 * embeddedDefaults in contracts/visualreport/embedded.go.
 *
 * @returns {{ panels: Array<{ panel: any, quietMeta: string }>, hidden: number }}
 */
export function askVisualPanels(visuals, now = Date.now()) {
  const raw = list(visuals);
  const panels = raw.slice(0, MAX_VISUALS).flatMap((visual, index) => {
    if (!visual || typeof visual !== "object" || Array.isArray(visual))
      return [];
    const panel = {
      id: `visual-${index + 1}`,
      project_id: "ask",
      author: "agent",
      provenance: "reported",
      observed_at: null,
      freshness: "unknown",
      source_ids: [],
      ...visual,
    };
    const { valid } = validateSnapshotReport({
      kind: "anx.visual-report",
      schema_version: 1,
      title: "Ask",
      summary: "Ask",
      generated_at: "2000-01-01T00:00:00Z",
      projects: [
        { id: panel.project_id, title: "Ask", summary: "Ask", outcome: "Ask" },
      ],
      sources: [],
      panels: [panel],
    });
    if (!valid || panel.source || panel.fallback) return [];
    // The byline already names the agent. Show a source line only when the
    // panel itself states one.
    const stated = visual.observed_at || visual.author;
    return [
      { panel, quietMeta: stated ? "" : snapshotStatus(panel, now).text },
    ];
  });
  return { panels, hidden: raw.length - panels.length };
}
