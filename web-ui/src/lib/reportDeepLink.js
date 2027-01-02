/** The dashboard position a URL asks for: `?entity=` and `#panel_id`. */
export function reportDeepLink(location = globalThis.location) {
  if (!location) return { entity: "", panelId: "" };
  let panelId = "";
  try {
    panelId = decodeURIComponent((location.hash ?? "").slice(1));
  } catch {
    // A malformed fragment names no panel.
  }
  return {
    entity: new URLSearchParams(location.search).get("entity")?.trim() ?? "",
    panelId,
  };
}

/** Tab and switch choices that bring a panel on screen, or null. */
export function switchesShowing(node, panelId) {
  if (!node || !panelId) return null;
  if (node.type === "panel") return node.panel_id === panelId ? {} : null;
  for (const item of node.items ?? []) {
    for (const child of item.children ?? []) {
      const inner = switchesShowing(child, panelId);
      if (inner) return { ...inner, [node.id]: item.id };
    }
  }
  for (const child of node.children ?? []) {
    const inner = switchesShowing(child, panelId);
    if (inner) return inner;
  }
  return null;
}

/** Open the folds around a panel and scroll to it. */
export function revealPanel(root, panelId) {
  const panel = [...(root?.querySelectorAll("[data-report-panel]") ?? [])].find(
    (node) => node.dataset.reportPanel === panelId,
  );
  for (
    let fold = panel?.closest("details");
    fold;
    fold = fold.parentElement?.closest("details")
  )
    fold.open = true;
  panel?.scrollIntoView?.({ block: "start" });
}
