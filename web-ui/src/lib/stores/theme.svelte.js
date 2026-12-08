/**
 * Light / dark appearance.
 *
 * A saved choice (`localStorage["anx.theme"]`) wins; without one the OS
 * preference decides and keeps deciding as it changes. The resolved theme is
 * applied as `data-theme` on <html>; static/theme-boot.js applies the same
 * rule before first paint so a reload never flashes the other theme.
 */

export const THEME_STORAGE_KEY = "anx.theme";
export const THEMES = /** @type {const} */ (["light", "dark"]);

/** @param {unknown} value */
export function normalizeTheme(value) {
  return value === "light" || value === "dark" ? value : "";
}

/**
 * @param {unknown} saved the stored choice, if any
 * @param {boolean} systemDark whether the OS prefers dark
 * @returns {"light" | "dark"}
 */
export function resolveTheme(saved, systemDark) {
  return normalizeTheme(saved) || (systemDark ? "dark" : "light");
}

/** @param {Storage | undefined | null} storage */
export function readSavedTheme(storage = globalThis.localStorage) {
  try {
    return normalizeTheme(storage?.getItem(THEME_STORAGE_KEY));
  } catch {
    return "";
  }
}

function systemQuery() {
  try {
    return globalThis.matchMedia?.("(prefers-color-scheme: dark)") ?? null;
  } catch {
    return null;
  }
}

export class ThemeStore {
  /** The explicit choice, or "" to follow the OS. */
  saved = $state("");
  systemDark = $state(false);
  resolved = $derived(resolveTheme(this.saved, this.systemDark));

  #started = false;

  /** Read the saved choice and follow OS changes. Safe to call repeatedly. */
  start() {
    if (this.#started || typeof document === "undefined") return () => {};
    this.#started = true;
    this.saved = readSavedTheme();
    const query = systemQuery();
    this.systemDark = Boolean(query?.matches);
    const onChange = (event) => {
      this.systemDark = Boolean(event.matches);
      this.apply();
    };
    query?.addEventListener?.("change", onChange);
    this.apply();
    return () => {
      query?.removeEventListener?.("change", onChange);
      this.#started = false;
    };
  }

  /** @param {"light" | "dark" | ""} theme "" forgets the choice and follows the OS. */
  set(theme) {
    this.saved = normalizeTheme(theme);
    try {
      if (this.saved) localStorage.setItem(THEME_STORAGE_KEY, this.saved);
      else localStorage.removeItem(THEME_STORAGE_KEY);
    } catch {
      /* The choice still applies for this tab. */
    }
    this.apply();
  }

  toggle() {
    this.set(this.resolved === "dark" ? "light" : "dark");
  }

  apply() {
    if (typeof document === "undefined") return;
    document.documentElement.dataset.theme = this.resolved;
  }
}

export const theme = new ThemeStore();
