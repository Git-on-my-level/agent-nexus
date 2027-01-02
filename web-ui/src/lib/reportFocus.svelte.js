import { getContext, setContext } from "svelte";

const REPORT_FOCUS_KEY = Symbol("anx-report-focus");

/** Normalize an optional entity string key. */
export function normalizeEntity(value) {
  return typeof value === "string" ? value.trim() : "";
}

/**
 * Ignore clicks that originated inside interactive descendants (links, buttons,
 * inputs) or while the user has an active text selection inside the row/tile.
 */
export function shouldIgnoreInteractiveClick(event) {
  const target = event?.target;
  const current = event?.currentTarget;
  if (target instanceof Element) {
    const interactive = target.closest(
      "a, button, input, select, textarea, summary, [role='button']",
    );
    if (interactive && interactive !== current) return true;
  }
  const selection =
    typeof window !== "undefined" ? window.getSelection?.()?.toString?.() : "";
  return Boolean(selection && selection.trim());
}

/**
 * Report-scoped reactive focus state shared across charts, tables, metric
 * strips, and comparison cards via Svelte context. Panels without matching
 * entities ignore `activeEntity` completely so unrelated panels never dim.
 */
export function createReportFocus() {
  let hoveredEntity = $state("");
  let pinnedEntity = $state("");
  const activeEntity = $derived(hoveredEntity || pinnedEntity);

  const chartSwatches = new Map();
  let swatchColors = $state.raw(new Map());

  function rebuildSwatches() {
    const merged = new Map();
    for (const map of chartSwatches.values()) {
      for (const [entity, color] of map) {
        if (entity && color && !merged.has(entity)) merged.set(entity, color);
      }
    }
    swatchColors = merged;
  }

  return {
    get hoveredEntity() {
      return hoveredEntity;
    },
    get pinnedEntity() {
      return pinnedEntity;
    },
    get activeEntity() {
      return activeEntity;
    },
    hoverEntity(entity) {
      hoveredEntity = normalizeEntity(entity);
    },
    clearHoverEntity(entity = "") {
      const target = normalizeEntity(entity);
      if (!target || hoveredEntity === target) hoveredEntity = "";
    },
    togglePinEntity(entity) {
      const target = normalizeEntity(entity);
      if (!target) return;
      if (pinnedEntity === target) {
        pinnedEntity = "";
        hoveredEntity = "";
      } else {
        hoveredEntity = "";
        pinnedEntity = target;
      }
    },
    pinEntity(entity) {
      hoveredEntity = "";
      pinnedEntity = normalizeEntity(entity);
    },
    clearPinEntity() {
      pinnedEntity = "";
      hoveredEntity = "";
    },
    registerSwatches(token, map) {
      if (map && map.size > 0) chartSwatches.set(token, map);
      else chartSwatches.delete(token);
      rebuildSwatches();
    },
    unregisterSwatches(token) {
      if (chartSwatches.delete(token)) rebuildSwatches();
    },
    colorFor(entity) {
      const target = normalizeEntity(entity);
      return target ? (swatchColors.get(target) ?? "") : "";
    },
  };
}

export function provideReportFocus() {
  const focus = createReportFocus();
  setContext(REPORT_FOCUS_KEY, focus);
  return focus;
}

export function useReportFocus() {
  return getContext(REPORT_FOCUS_KEY) ?? null;
}
