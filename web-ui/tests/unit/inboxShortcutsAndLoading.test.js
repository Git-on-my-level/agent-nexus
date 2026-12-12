// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it, vi } from "vitest";

import ShortcutsPopover from "../../src/lib/components/inbox/ShortcutsPopover.svelte";
import ThreadList from "../../src/lib/components/inbox/ThreadList.svelte";
import {
  SHORTCUT_GROUPS,
  SHORTCUT_SHEET,
  inboxShortcut,
  shortcutKeys,
} from "../../src/lib/inboxThreadShortcuts.js";
import { listViewState, showListCount } from "../../src/lib/inboxListView.js";
import { inboxHarness } from "./inboxHarness.js";

afterEach(() => cleanup());

describe("shortcut sheet", () => {
  it("groups every binding the shell handles", () => {
    expect(SHORTCUT_GROUPS.map((g) => g.title)).toEqual([
      "Move",
      "Decide",
      "Write",
      "Go",
    ]);
    expect(SHORTCUT_SHEET).toHaveLength(
      SHORTCUT_GROUPS.reduce((n, g) => n + g.items.length, 0),
    );
    const combos = SHORTCUT_SHEET.map(([k]) => k);
    expect(combos).toEqual(
      expect.arrayContaining([
        "J / K",
        "1 – 9",
        "E",
        "S",
        "R",
        "Mod / Enter",
        "?",
      ]),
    );
  });

  it("draws keys, with the platform modifier", () => {
    expect(shortcutKeys("Mod / Enter", "⌘")).toEqual(["⌘", "Enter"]);
    expect(shortcutKeys("J / K")).toEqual(["J", "K"]);
    expect(shortcutKeys("/")).toEqual(["/"]);
    expect(shortcutKeys("1 – 9")).toEqual(["1 – 9"]);
  });

  it("? toggles the sheet only outside text fields", () => {
    const body = { key: "?", target: { tagName: "BODY" } };
    expect(inboxShortcut(body)).toEqual({ action: "shortcuts" });
    expect(
      inboxShortcut({ key: "?", target: { tagName: "TEXTAREA" } }),
    ).toBeNull();
  });
});

describe("ShortcutsPopover", () => {
  it("is a non-modal labelled panel that Esc and ? close", async () => {
    const onClose = vi.fn();
    const view = render(ShortcutsPopover, { props: { onClose } });
    const panel = view.getByRole("dialog", { name: "Keyboard shortcuts" });
    expect(panel.getAttribute("aria-modal")).toBe("false");
    expect(panel.textContent).toContain("Pick a proposal option");
    await fireEvent.keyDown(window, { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(1);
    await fireEvent.keyDown(window, { key: "?" });
    expect(onClose).toHaveBeenCalledTimes(2);
    // Triage keys pass through untouched.
    const j = new KeyboardEvent("keydown", { key: "j", cancelable: true });
    window.dispatchEvent(j);
    expect(j.defaultPrevented).toBe(false);
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("closes on a click outside, not inside", async () => {
    const onClose = vi.fn();
    const view = render(ShortcutsPopover, { props: { onClose } });
    await fireEvent.pointerDown(view.getByRole("dialog"));
    expect(onClose).not.toHaveBeenCalled();
    await fireEvent.pointerDown(document.body);
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});

describe("list loading state", () => {
  it("shows skeletons until the first read, never a provisional empty", () => {
    expect(listViewState({})).toBe("skeleton");
    expect(listViewState({ loaded: true, loading: true })).toBe("skeleton");
    expect(listViewState({ loaded: true })).toBe("empty");
    expect(listViewState({ loaded: true, hasFilters: true })).toBe("no-match");
    expect(listViewState({ loaded: true, error: "x" })).toBe("error");
    expect(listViewState({ loading: true, rowCount: 3 })).toBe("rows");
  });

  it("hides the count while it is provisional", () => {
    expect(showListCount({ loaded: false, count: 4 })).toBe(false);
    expect(showListCount({ loaded: true, loading: true, count: 0 })).toBe(
      false,
    );
    expect(showListCount({ loaded: true, count: 0 })).toBe(false);
    expect(showListCount({ loaded: true, loading: true, count: 4 })).toBe(true);
  });

  it("ThreadList paints skeleton rows before the first read lands", () => {
    const h = inboxHarness();
    Object.assign(h.ui, { mobile: false });
    const view = render(ThreadList, { props: { now: 0 }, context: h.context });
    const rows = view.container.querySelectorAll(".skeleton-row");
    expect(rows.length).toBeGreaterThan(0);
    expect(view.container.querySelector(".thread-list-empty")).toBeNull();
    expect(view.container.textContent).toContain("Loading threads…");
    expect(
      view.container.querySelector(".thread-list-scope").textContent.trim(),
    ).toBe("");
  });

  it("ThreadList shows the empty state once loaded", async () => {
    const h = inboxHarness();
    Object.assign(h.ui, { mobile: false });
    h.store.loaded = true;
    const view = render(ThreadList, { props: { now: 0 }, context: h.context });
    expect(view.container.querySelectorAll(".skeleton-row")).toHaveLength(0);
    expect(view.container.querySelector(".thread-list-empty")).not.toBeNull();
  });
});
