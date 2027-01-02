<script module>
  /**
   * One authored icon set on a 16-unit grid with a 1.5 stroke. Shapes are
   * SVG markup strings, rendered with {@html}; every string is a literal in
   * this file, never data. `solid` children fill instead of stroking.
   */
  export const ICON_PATHS = {
    inbox:
      '<path d="M2.5 9.25h3l1 1.5h3l1-1.5h3"/><path d="M4.1 3.5h7.8l1.6 5.75v3.25a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1V9.25z"/>',
    clock: '<circle cx="8" cy="8" r="5.75"/><path d="M8 5v3.1l2 1.3"/>',
    moon: '<path d="M13.1 9.7A5.4 5.4 0 1 1 6.3 2.9a4.3 4.3 0 0 0 6.8 6.8z"/>',
    done: '<circle cx="8" cy="8" r="5.75"/><path d="M5.6 8.15l1.65 1.65 3.2-3.45"/>',
    check: '<path d="M3.5 8.4l3 3 6-6.8"/>',
    compose:
      '<path d="M7.75 2.75h-3.5a1.5 1.5 0 0 0-1.5 1.5v7.5a1.5 1.5 0 0 0 1.5 1.5h7.5a1.5 1.5 0 0 0 1.5-1.5v-3.5"/><path d="M11.55 2.45a1.35 1.35 0 0 1 1.95 1.9L8.3 9.6l-2.55.65.65-2.55z"/>',
    search: '<circle cx="7.2" cy="7.2" r="4.45"/><path d="M10.5 10.5l3 3"/>',
    filter: '<path d="M2.75 4.5h10.5M4.75 8h6.5M6.75 11.5h2.5"/>',
    chevD: '<path d="M4.75 6.25 8 9.5l3.25-3.25"/>',
    chevU: '<path d="M4.75 9.75 8 6.5l3.25 3.25"/>',
    chevR: '<path d="M6.25 4.75 9.5 8l-3.25 3.25"/>',
    chevL: '<path d="M9.75 4.25 6 8l3.75 3.75"/>',
    more: '<circle class="solid" cx="3.6" cy="8" r="1.05"/><circle class="solid" cx="8" cy="8" r="1.05"/><circle class="solid" cx="12.4" cy="8" r="1.05"/>',
    split:
      '<circle cx="4.75" cy="3.6" r="1.5"/><circle cx="4.75" cy="12.4" r="1.5"/><circle cx="11.25" cy="5.6" r="1.5"/><path d="M4.75 5.1v5.8"/><path d="M11.25 7.1c0 2.4-2.1 3.1-4.6 3.9"/>',
    link: '<path d="M6.9 9.1a2.5 2.5 0 0 0 3.55 0l2.05-2.05a2.5 2.5 0 0 0-3.55-3.55l-.6.6"/><path d="M9.1 6.9a2.5 2.5 0 0 0-3.55 0L3.5 8.95a2.5 2.5 0 0 0 3.55 3.55l.6-.6"/>',
    send: '<path d="M8 12.75V3.5M4.25 7.1 8 3.35l3.75 3.75"/>',
    arrowD: '<path d="M8 3.25v9.25M4.25 8.9 8 12.65l3.75-3.75"/>',
    arrowR: '<path d="M2.75 8h9.75M8.75 4.25 12.5 8l-3.75 3.75"/>',
    sun: '<circle cx="8" cy="8" r="2.6"/><path d="M8 1.9v1.3M8 12.8v1.3M1.9 8h1.3M12.8 8h1.3M3.7 3.7l.9.9M11.4 11.4l.9.9M3.7 12.3l.9-.9M11.4 4.6l.9-.9"/>',
    menu: '<path d="M2.75 4.75h10.5M2.75 8h10.5M2.75 11.25h10.5"/>',
    x: '<path d="M4.25 4.25l7.5 7.5M11.75 4.25l-7.5 7.5"/>',
    alert:
      '<path d="M7.13 2.9a1 1 0 0 1 1.74 0l5.2 9.1a1 1 0 0 1-.87 1.5H2.8a1 1 0 0 1-.87-1.5z"/><path d="M8 6.4v2.9"/><circle class="solid" cx="8" cy="11.25" r=".8"/>',
    at: '<circle cx="8" cy="8" r="2.35"/><path d="M10.35 8v.85a1.8 1.8 0 0 0 3.6 0V8A5.95 5.95 0 1 0 11.6 12.8"/>',
    handoff:
      '<path d="M2.75 5.25h8.75M9.25 3l2.25 2.25-2.25 2.25"/><path d="M13.25 10.75H4.5M6.75 8.5 4.5 10.75 6.75 13"/>',
    layers:
      '<path d="M8 2.6 13.5 5.4 8 8.2 2.5 5.4z"/><path d="M2.5 8.1 8 10.9l5.5-2.8"/><path d="M2.5 10.7 8 13.5l5.5-2.8"/>',
    doc: '<path d="M4.25 2.25h4.9l2.6 2.6v8.9h-7.5z"/><path d="M9 2.4v2.6h2.6M6 8.25h4M6 10.75h2.75"/>',
    dashboard:
      '<rect x="2.25" y="2.75" width="11.5" height="10.5" rx="1.25"/><path d="M5.25 10.75V8.25M8 10.75v-5M10.75 10.75V7"/>',
    agents:
      '<circle cx="6.1" cy="5.6" r="2.3"/><path d="M2.25 13.25c.35-2.2 1.85-3.6 3.85-3.6s3.5 1.4 3.85 3.6"/><path d="M10.6 3.45a2.3 2.3 0 0 1 0 4.3M12.1 9.95c.95.55 1.55 1.6 1.75 3.3"/>',
    key: '<circle cx="5.4" cy="10.6" r="2.7"/><path d="M7.35 8.65 12.75 3.25M11.1 4.9l1.6 1.6M9.4 6.6l1.3 1.3"/>',
    keyboard:
      '<rect x="1.75" y="4" width="12.5" height="8" rx="1.6"/><path d="M4.4 6.8h.01M6.8 6.8h.01M9.2 6.8h.01M11.6 6.8h.01M5.4 9.4h5.2"/>',
    eye: '<path d="M1.75 8s2.3-4.25 6.25-4.25S14.25 8 14.25 8 11.95 12.25 8 12.25 1.75 8 1.75 8z"/><circle cx="8" cy="8" r="1.85"/>',
    undo: '<path d="M5.4 4.1 2.9 6.6l2.5 2.5"/><path d="M2.9 6.6h6.35a3.25 3.25 0 0 1 0 6.5H7.2"/>',
    book: '<path d="M3 12.9V3.6a1.35 1.35 0 0 1 1.35-1.35h8.4v9.4H4.35A1.35 1.35 0 0 0 3 12.9a1.35 1.35 0 0 0 1.35 1.35h8.4"/>',
    run: '<path d="M13.1 8a5.1 5.1 0 1 1-1.5-3.6"/><path d="M13.1 2.6v2.6h-2.6"/>',
    shield:
      '<path d="M8 2 12.9 3.8v3.9c0 3-2.15 5.15-4.9 6.3-2.75-1.15-4.9-3.3-4.9-6.3V3.8z"/>',
    spark: '<path d="M8 2.5v3M8 10.5v3M2.5 8h3M10.5 8h3"/>',
    inboxes:
      '<path d="M4.75 1.75h6.5"/><path d="M2.5 10h3l1 1.5h3l1-1.5h3"/><path d="M4.1 4.5h7.8l1.6 5.5v2.75a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1V10z"/>',
    inboxIn:
      '<path d="M8 2.5v6.25M5.5 6.4 8 8.9l2.5-2.5"/><path d="M2.5 9.25h3l1 1.5h3l1-1.5h3v3.25a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1z"/>',
    settings:
      '<circle cx="8" cy="8" r="2.1"/><path d="M8 1.9v1.6M8 12.5v1.6M3.7 3.7l1.1 1.1M11.2 11.2l1.1 1.1M1.9 8h1.6M12.5 8h1.6M3.7 12.3l1.1-1.1M11.2 4.8l1.1-1.1"/>',
    sliders:
      '<path d="M2.75 4.75h6.5M12.25 4.75h1M2.75 11.25h1M6.75 11.25h6.5"/><circle cx="10.75" cy="4.75" r="1.5"/><circle cx="5.25" cy="11.25" r="1.5"/>',
    bell: '<path d="M4.1 11.25V7.4a3.9 3.9 0 0 1 7.8 0v3.85l1.1 1.25H3z"/><path d="M6.6 13.6a1.5 1.5 0 0 0 2.8 0"/>',
    archive:
      '<rect x="2.25" y="3" width="11.5" height="3" rx=".8"/><path d="M3.25 6v6.25a1 1 0 0 0 1 1h7.5a1 1 0 0 0 1-1V6M6.5 8.75h3"/>',
    plug: '<path d="M5.75 2.5v3M10.25 2.5v3M4 5.5h8v2.25a4 4 0 0 1-8 0zM8 11.75v1.75"/>',
    audit:
      '<path d="M5.75 4.25h7M5.75 8h7M5.75 11.75h7"/><circle class="solid" cx="3.25" cy="4.25" r=".8"/><circle class="solid" cx="3.25" cy="8" r=".8"/><circle class="solid" cx="3.25" cy="11.75" r=".8"/>',
    threads:
      '<path d="M2.75 4.25h10.5M2.75 8h7.5M2.75 11.75h4.5"/><path d="M11.75 10.25v3M10.25 11.75h3"/>',
    signOut:
      '<path d="M9.75 3.25h2.5a1 1 0 0 1 1 1v7.5a1 1 0 0 1-1 1h-2.5"/><path d="M7.25 5.25 4.5 8l2.75 2.75M4.75 8h6"/>',
    user: '<circle cx="8" cy="5.6" r="2.6"/><path d="M2.9 13.4c.5-2.5 2.6-4 5.1-4s4.6 1.5 5.1 4"/>',
    persona:
      '<circle cx="8" cy="5.6" r="2.6"/><path d="M2.9 13.4c.5-2.5 2.6-4 5.1-4s4.6 1.5 5.1 4"/><path d="M12 2.5l1.5 1.5L12 5.5"/>',
    brand: '<circle cx="6" cy="8" r="3.6"/><circle cx="10" cy="8" r="3.6"/>',
    laptop:
      '<path d="M3.75 4.25h8.5a.75.75 0 0 1 .75.75v5.5H3V5a.75.75 0 0 1 .75-.75z"/><path d="M1.75 12.25h12.5"/>',
    desktop:
      '<rect x="2.75" y="3" width="10.5" height="7.5" rx="1"/><path d="M6 13.25h4M8 10.5v2.75"/>',
    server:
      '<rect x="2.75" y="3" width="10.5" height="4.25" rx="1"/><rect x="2.75" y="8.75" width="10.5" height="4.25" rx="1"/><path d="M5 5.12h.01M5 10.88h.01"/>',
  };

  /**
   * Stroke icons that still use a 24-unit path. Names that already exist in
   * ICON_PATHS stay on the 16-unit set.
   */
  export const STROKE_ICONS = {
    trash:
      "M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0",
    reply: "M3 10h10a5 5 0 0 1 0 10M3 10l4-4M3 10l4 4",
    replyTo: "M9 14 4 9l5-5M4 9h11a5 5 0 0 1 5 5v0a5 5 0 0 1-5 5h-3",
    comment:
      "M8 12h8M8 8h8m-8 8h5m-9 3.5V6a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H9l-5 3.5Z",
    host: "M4 5.5h16v10H4zM9 19.5h6M12 15.5v4",
    external: "M13.5 6H15v9a1.5 1.5 0 0 1-1.5 1.5H6M10 6h6m0 0v6m0-6L8.25 13.5",
    info: "m11.25 11.25.041-.02a.75.75 0 0 1 1.063.852l-.708 2.836a.75.75 0 0 0 1.063.853l.041-.021M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Zm-9-3.75h.008v.008H12V8.25Z",
  };

  /** Older names for glyphs that already live in ICON_PATHS. */
  const ICON_ALIASES = {
    close: "x",
    xMark: "x",
    chevronRight: "chevR",
    chevronDown: "chevD",
    chevronLeft: "chevL",
  };

  /**
   * Shell navigation glyphs for the command palette. Drawn on a 24 viewBox.
   * An unknown key used to fall back to the inbox tray in silence.
   */
  const NAV_ICONS = {
    search: "M21 21l-4.35-4.35M17 10.5a6.5 6.5 0 11-13 0 6.5 6.5 0 0113 0z",
    overview: "M4 4h7v7H4V4zm9 0h7v7h-7V4zM4 13h7v7H4v-7zm9 0h7v7h-7v-7z",
    inbox:
      "M20 13V6a2 2 0 00-2-2H6a2 2 0 00-2 2v7m16 0v5a2 2 0 01-2 2H6a2 2 0 01-2-2v-5m16 0h-2.586a1 1 0 00-.707.293l-2.414 2.414a1 1 0 01-.707.293h-3.172a1 1 0 01-.707-.293l-2.414-2.414A1 1 0 006.586 13H4",
    agents: "M3 12h4l3-7 4 14 3-7h4",
    tasks: "M4 6h.01M8 6h8M4 12h.01M8 12h8M4 18h.01M8 18h8",
    docs: "M14 3H7a2 2 0 00-2 2v14a2 2 0 002 2h10a2 2 0 002-2V8m-5-5l5 5m-5-5v5h5M9 13h6M9 17h4",
    access:
      "M16 19v-1a4 4 0 00-4-4H6a4 4 0 00-4 4v1M9 4a3 3 0 110 6 3 3 0 010-6zm13 15v-1a4 4 0 00-3-3.87M16 4.13a4 4 0 010 7.75",
    secrets:
      "M13 10.5a5.5 5.5 0 11-7.78 7.78A5.5 5.5 0 0113 10.5zM21 2l-9.6 9.6M15.5 7.5l3 3L22 7l-3-3",
    integrations: "M9 3v4M15 3v4M6 7h12v4a6 6 0 01-12 0V7zM12 17v4",
    bell: "M15 17h5l-1.4-1.4A2 2 0 0118 14.2V11a6 6 0 00-12 0v3.2a2 2 0 01-.6 1.4L4 17h5m6 0a3 3 0 01-6 0m6 0H9",
    audit: "M3 3v5h5M3.05 13A9 9 0 106 5.3L3 8M12 7.5V12l3 2",
    threads: "M6 4v16M6 7h12M6 12h9M6 17h11",
    more: "M5 12h.01M12 12h.01M19 12h.01",
    account:
      "M13.5 6H5.25A2.25 2.25 0 003 8.25v10.5A2.25 2.25 0 005.25 21h10.5A2.25 2.25 0 0018 18.75V10.5M19.5 3v6m0 0h-6m6 0l-9 9",
    persona:
      "M12 12a4 4 0 100-8 4 4 0 000 8zM4 21v-1a6 6 0 016-6h2.5M16 18l2 2 4-4",
    signOut:
      "M15.75 9V5.25A2.25 2.25 0 0013.5 3h-6a2.25 2.25 0 00-2.25 2.25v13.5A2.25 2.25 0 007.5 21h6a2.25 2.25 0 002.25-2.25V15m3 0l3-3m0 0l-3-3m3 3H9",
  };

  /**
   * Path data for a shell nav glyph.
   *
   * @param {string} key
   * @returns {string}
   */
  export function navIconPath(key) {
    const path = NAV_ICONS[key];
    if (path) return path;
    if (import.meta.env?.DEV) {
      console.error(
        `navIconPath: unknown icon key ${JSON.stringify(key)}. Add it to NAV_ICONS in src/lib/components/ui/Icon.svelte.`,
      );
    }
    return NAV_ICONS.inbox;
  }

  /**
   * @param {string} name
   * @returns {{ kind: "markup", markup: string } | { kind: "stroke", d: string } | { kind: "empty" }}
   */
  export function resolveIcon(name) {
    const key = ICON_ALIASES[name] ?? name;
    if (ICON_PATHS[key]) return { kind: "markup", markup: ICON_PATHS[key] };
    if (STROKE_ICONS[key]) return { kind: "stroke", d: STROKE_ICONS[key] };
    return { kind: "empty" };
  }
</script>

<script>
  /** @type {{ name: string, class?: string, label?: string, title?: string }} */
  let { name, class: extraClass = "", label = "", title = "" } = $props();
  const icon = $derived(resolveIcon(name));
  const accessible = $derived(label || title);
</script>

<svg
  class="icon {extraClass}"
  viewBox={icon.kind === "stroke" ? "0 0 24 24" : "0 0 16 16"}
  aria-hidden={accessible ? undefined : "true"}
  role={accessible ? "img" : undefined}
  aria-label={accessible || undefined}
  focusable="false"
  data-icon={name}
>
  {#if title && !label}<title>{title}</title>{/if}
  {#if icon.kind === "markup"}
    <!-- eslint-disable-next-line svelte/no-at-html-tags -- literal icon markup from ICON_PATHS above, never data -->
    {@html icon.markup}
  {:else if icon.kind === "stroke"}
    <path d={icon.d} />
  {/if}
</svg>
