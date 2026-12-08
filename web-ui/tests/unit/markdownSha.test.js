// @vitest-environment jsdom
import { describe, expect, it } from "vitest";

import { wrapCommitShas } from "../../src/lib/markdownSha.js";

const SHA = "4e1a6af2ae08cc74f6a30e19ba4f6c59719325e0";

function host(html) {
  const root = document.createElement("article");
  root.innerHTML = html;
  return root;
}

describe("wrapCommitShas", () => {
  it("wraps a bare SHA in prose with head, hidden middle and tail", () => {
    const root = host(`<p>Head: ${SHA} merged</p>`);
    expect(wrapCommitShas(root)).toBe(1);
    const chip = root.querySelector(".md-sha");
    expect(chip.tagName).toBe("CODE");
    expect(chip.getAttribute("data-sha")).toBe(SHA);
    expect(chip.querySelector(".md-sha-head").textContent).toBe("4e1a6af2");
    expect(chip.querySelector(".md-sha-tail").textContent).toBe("25e0");
    // The whole value stays in the text for search and copy.
    expect(root.textContent).toBe(`Head: ${SHA} merged`);
  });

  it("uses a span inside inline code and skips pre, links and repeats", () => {
    const root = host(
      `<p><code>${SHA}</code> <a href="#">${SHA}</a></p><pre><code>${SHA}</code></pre>`,
    );
    expect(wrapCommitShas(root)).toBe(1);
    expect(root.querySelector("p > code > span.md-sha")).not.toBeNull();
    expect(root.querySelector("a .md-sha")).toBeNull();
    expect(root.querySelector("pre .md-sha")).toBeNull();
    expect(wrapCommitShas(root)).toBe(0);
  });

  it("leaves short hashes, longer hex runs and top-level text alone", () => {
    const root = host(`${SHA}<p>abc1234 and ${SHA}ff</p>`);
    expect(wrapCommitShas(root)).toBe(0);
  });
});
