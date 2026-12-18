import { describe, expect, it } from "vitest";

import {
  INITIATIVE_LANES,
  layoutPatch,
  watchRedirect,
  watchView,
} from "../../src/lib/watchView.js";

const view = (query) => watchView(new URLSearchParams(query));
const redirect = (query) => watchRedirect(new URLSearchParams(query));

describe("watchView", () => {
  it("lands on the reader's first pinned tab, named by no tab", () => {
    expect(view("")).toEqual({ tab: "", layout: "list" });
  });

  it("keeps the Loops board on the Loops tab", () => {
    expect(view("tab=loops&view=board")).toEqual({
      tab: "loops",
      layout: "board",
    });
    expect(view("tab=loops&layout=board")).toEqual({
      tab: "loops",
      layout: "board",
    });
    expect(view("tab=loops")).toEqual({ tab: "loops", layout: "list" });
    expect(view("tab=loops&view=lanes")).toEqual({
      tab: "loops",
      layout: "board",
    });
  });

  it("still lands old tab links", () => {
    expect(view("view=loops")).toEqual({ tab: "loops", layout: "list" });
    expect(view("dashboard=metrics")).toEqual({
      tab: "dashboard",
      layout: "list",
    });
  });

  it("opens Trends, which has no layout", () => {
    expect(view("tab=trends&view=lanes")).toEqual({
      tab: "trends",
      layout: "list",
    });
  });

  it("has no layout on a dashboard", () => {
    expect(view("tab=dashboard&view=lanes").layout).toBe("list");
  });

  it("ignores unknown values, including the retired Initiatives tab", () => {
    expect(view("tab=nope&view=grid")).toEqual({ tab: "", layout: "list" });
    expect(view("tab=initiatives").tab).toBe("");
  });
});

describe("watchRedirect", () => {
  it("sends old Initiatives and Lanes links to /initiatives Lanes", () => {
    expect(redirect("tab=initiatives")).toBe(INITIATIVE_LANES);
    expect(redirect("view=lanes")).toBe(INITIATIVE_LANES);
    expect(redirect("view=board")).toBe(INITIATIVE_LANES);
    expect(redirect("layout=board")).toBe(INITIATIVE_LANES);
    expect(INITIATIVE_LANES).toBe("/initiatives?view=lanes");
  });

  it("leaves Watch views where they are", () => {
    expect(redirect("")).toBe("");
    expect(redirect("tab=loops")).toBe("");
    expect(redirect("tab=loops&view=board")).toBe("");
    expect(redirect("tab=trends")).toBe("");
    expect(redirect("view=loops")).toBe("");
    expect(redirect("dashboard=metrics&view=lanes")).toBe("");
  });
});

describe("layoutPatch", () => {
  it("writes ?view= and drops the old ?layout=", () => {
    expect(layoutPatch("board")).toEqual({ view: "board", layout: "" });
    expect(layoutPatch("list")).toEqual({ view: "", layout: "" });
  });
});
