import { describe, expect, it } from "vitest";

import {
  builtinPinsKey,
  builtinsAfterRemoval,
  pinnedTabs,
  readBuiltinPins,
  reorderTabs,
  writeBuiltinPins,
} from "../../src/lib/watchLayout.js";

const memory = () => {
  const map = new Map();
  return {
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => map.set(key, String(value)),
    removeItem: (key) => map.delete(key),
    map,
  };
};
const ids = (tabs) => tabs.map((tab) => tab.id);

describe("built-in pins", () => {
  it("round-trips per reader and drops unknown views", () => {
    const store = memory();
    expect(readBuiltinPins("a", store)).toEqual({});
    expect(
      writeBuiltinPins("a", { loops: 1, initiatives: 0, trends: "x" }, store),
    ).toEqual({ loops: 1 });
    expect(readBuiltinPins("a", store)).toEqual({ loops: 1 });
    expect(readBuiltinPins("b", store)).toEqual({});
    writeBuiltinPins("a", {}, store);
    expect(store.map.has(builtinPinsKey("a"))).toBe(false);
  });

  it("reads a corrupt or blocked store as no pins", () => {
    const store = memory();
    store.setItem(builtinPinsKey("a"), "{nope");
    expect(readBuiltinPins("a", store)).toEqual({});
    const blocked = {
      getItem() {
        throw new Error("denied");
      },
      setItem() {
        throw new Error("denied");
      },
    };
    expect(readBuiltinPins("a", blocked)).toEqual({});
    expect(writeBuiltinPins("a", { trends: 0 }, blocked)).toEqual({
      trends: 0,
    });
  });
});

describe("pinnedTabs", () => {
  it("keeps core's dashboard order and places each built-in view", () => {
    expect(
      ids(pinnedTabs(["document:a", "document:b"], { trends: 0, loops: 2 })),
    ).toEqual(["trends", "document:a", "loops", "document:b"]);
  });

  it("clamps a place past the end", () => {
    expect(ids(pinnedTabs(["document:a"], { loops: 9 }))).toEqual([
      "document:a",
      "loops",
    ]);
    expect(ids(pinnedTabs([], {}))).toEqual([]);
  });
});

describe("reorderTabs", () => {
  const tabs = pinnedTabs(["document:a", "document:b"], { loops: 1 });

  it("makes a dashboard first with one core move", () => {
    expect(reorderTabs(tabs, "document:b", 0)).toEqual({
      builtins: { loops: 2 },
      move: { ref: "document:b", to: 0 },
    });
  });

  it("moves a built-in view on this device only", () => {
    expect(reorderTabs(tabs, "loops", 0)).toEqual({
      builtins: { loops: 0 },
      move: null,
    });
  });

  it("asks core for nothing when dashboards keep their order", () => {
    // a, loops, b -> loops, a, b: a is still the first dashboard.
    expect(reorderTabs(tabs, "document:a", 1)).toEqual({
      builtins: { loops: 0 },
      move: null,
    });
  });

  it("does nothing for an unknown tab or the same place", () => {
    expect(reorderTabs(tabs, "document:z", 0)).toBeNull();
    expect(reorderTabs(tabs, "loops", 1)).toBeNull();
    expect(reorderTabs(tabs, "document:b", 9)).toBeNull();
  });
});

describe("builtinsAfterRemoval", () => {
  it("preserves remaining tab order when removing an earlier dashboard", () => {
    const tabs = pinnedTabs(["document:a", "document:b"], {
      loops: 1,
      trends: 3,
    });
    // [a, loops, b, trends] -> remove a -> [loops, b, trends]
    const nextBuiltins = builtinsAfterRemoval(tabs, "document:a");
    expect(nextBuiltins).toEqual({ loops: 0, trends: 2 });
    expect(ids(pinnedTabs(["document:b"], nextBuiltins))).toEqual([
      "loops",
      "document:b",
      "trends",
    ]);
  });
});
