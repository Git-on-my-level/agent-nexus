// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  THEME_STORAGE_KEY,
  ThemeStore,
  normalizeTheme,
  readSavedTheme,
  resolveTheme,
} from "../../src/lib/stores/theme.svelte.js";

function mockSystem(dark) {
  const listeners = new Set();
  const query = {
    matches: dark,
    addEventListener: (_t, fn) => listeners.add(fn),
    removeEventListener: (_t, fn) => listeners.delete(fn),
  };
  window.matchMedia = vi.fn(() => query);
  return {
    flip(next) {
      query.matches = next;
      for (const fn of listeners) fn({ matches: next });
    },
    listeners,
  };
}

describe("theme", () => {
  beforeEach(() => {
    localStorage.clear();
    delete document.documentElement.dataset.theme;
  });
  afterEach(() => vi.restoreAllMocks());

  it("resolves a saved choice before the OS preference", () => {
    expect(resolveTheme("light", true)).toBe("light");
    expect(resolveTheme("", true)).toBe("dark");
    expect(resolveTheme("sepia", false)).toBe("light");
    expect(normalizeTheme("dark")).toBe("dark");
    expect(normalizeTheme(null)).toBe("");
  });

  it("reads storage defensively", () => {
    localStorage.setItem(THEME_STORAGE_KEY, "dark");
    expect(readSavedTheme()).toBe("dark");
    const broken = {
      getItem() {
        throw new Error("blocked");
      },
    };
    expect(readSavedTheme(broken)).toBe("");
  });

  it("follows the OS until the reader picks, then persists the pick", () => {
    const system = mockSystem(true);
    const theme = new ThemeStore();
    const stop = theme.start();
    expect(document.documentElement.dataset.theme).toBe("dark");

    system.flip(false);
    expect(document.documentElement.dataset.theme).toBe("light");

    theme.toggle();
    expect(theme.resolved).toBe("dark");
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");

    // An explicit pick is not overridden by the OS.
    system.flip(false);
    expect(document.documentElement.dataset.theme).toBe("dark");

    theme.set("");
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBeNull();
    expect(document.documentElement.dataset.theme).toBe("light");

    stop();
    expect(system.listeners.size).toBe(0);
  });

  it("restores a saved choice on start", () => {
    mockSystem(false);
    localStorage.setItem(THEME_STORAGE_KEY, "dark");
    const theme = new ThemeStore();
    theme.start();
    expect(theme.resolved).toBe("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
  });
});
