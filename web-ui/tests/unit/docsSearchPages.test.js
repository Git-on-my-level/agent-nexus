import { describe, expect, it, vi } from "vitest";

import {
  SEARCH_PAGE_CEILING,
  searchDocumentPages,
} from "../../src/lib/docsSearchPages.js";

/** A search whose page `n` resolves only when `answer(n)` is called. */
function heldSearch(pages) {
  const waiting = new Map();
  const search = vi.fn(({ cursor }) => {
    const index = cursor ? Number(cursor) : 0;
    return new Promise((resolve) => waiting.set(index, resolve));
  });
  const answer = async (index) => {
    waiting.get(index)({
      documents: pages[index] ?? [],
      next_cursor: index + 1 < pages.length ? String(index + 1) : "",
    });
    for (let i = 0; i < 4; i += 1) await Promise.resolve();
  };
  return { search, answer };
}

describe("searchDocumentPages", () => {
  it("hands over the first page before asking for the second", async () => {
    const { search, answer } = heldSearch([["a", "b"], ["c"]]);
    const onPage = vi.fn();
    const done = searchDocumentPages(search, "q", {
      isCurrent: () => true,
      onPage,
    });
    await answer(0);
    expect(onPage).toHaveBeenCalledTimes(1);
    expect(onPage).toHaveBeenLastCalledWith(["a", "b"]);
    expect(search).toHaveBeenLastCalledWith({ q: "q", cursor: "1" });
    await answer(1);
    expect(onPage).toHaveBeenLastCalledWith(["a", "b", "c"]);
    await expect(done).resolves.toEqual({
      documents: ["a", "b", "c"],
      truncated: false,
    });
  });

  it("drops late pages once a newer load is current", async () => {
    const { search, answer } = heldSearch([["a"], ["b"]]);
    let current = true;
    const onPage = vi.fn();
    const done = searchDocumentPages(search, "q", {
      isCurrent: () => current,
      onPage,
    });
    await answer(0);
    current = false;
    await answer(1);
    expect(onPage).toHaveBeenCalledTimes(1);
    await expect(done).resolves.toBeNull();
  });

  it("reports truncation when the ceiling stops it", async () => {
    const pages = Array.from({ length: SEARCH_PAGE_CEILING + 3 }, (_, i) => [
      `d${i}`,
    ]);
    const search = vi.fn(async ({ cursor }) => {
      const index = cursor ? Number(cursor) : 0;
      return {
        documents: pages[index],
        next_cursor: index + 1 < pages.length ? String(index + 1) : "",
      };
    });
    const found = await searchDocumentPages(search, "q", {
      isCurrent: () => true,
      onPage: () => {},
    });
    expect(search).toHaveBeenCalledTimes(SEARCH_PAGE_CEILING + 1);
    expect(found.documents).toHaveLength(SEARCH_PAGE_CEILING + 1);
    expect(found.truncated).toBe(true);
  });
});
