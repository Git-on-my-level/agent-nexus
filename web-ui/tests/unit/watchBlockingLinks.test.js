// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { readable } from "svelte/store";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("$app/stores", () => ({
  page: readable({
    url: new URL("http://localhost/o/acme/w/main/watch"),
    params: { organization: "acme", workspace: "main" },
  }),
}));
vi.mock("$lib/coreClient", () => ({ coreClient: { getWork: vi.fn() } }));
vi.mock("$lib/workCache.js", () => ({
  readWorkSnapshot: vi.fn(() => null),
  prefetchWork: vi.fn(() => new Promise(() => {})),
}));

import InitiativeRollupList from "../../src/lib/components/watch/InitiativeRollupList.svelte";
import { attentionLink } from "../../src/lib/watchList.js";
import { decisionIndex } from "../../src/lib/watchRollup.js";

const NOW = Date.parse("2026-10-24T12:00:00Z");
const daysAgo = (n) => new Date(NOW - n * 86_400_000).toISOString();

const row = (extra = {}) => ({
  ref: "card:launch",
  id: "launch",
  title: "Launch",
  state: "moving",
  section: "blocked",
  proposed: false,
  promise: null,
  pastPromiseFor: 0,
  lastEvidenceAt: daysAgo(1),
  progress: null,
  blockedCount: 2,
  waitingOnYouCount: 0,
  parentRef: null,
  rollup: { total: 0, byState: {}, children: [] },
  ...extra,
});

const hrefs = {
  inbox: (id) => `/inbox/${encodeURIComponent(id)}`,
  initiative: (r) => `/initiatives/${r.id}#initiative-decisions`,
};

const brief = (decisions) => ({ decisions });
const decision = (extra) => ({
  ref: "ask:1",
  inboxItemId: "inbox:review:1",
  title: "Pick the launch region",
  subject: { ref: "card:launch", title: "Launch" },
  blocks: [],
  ...extra,
});

describe("attentionLink", () => {
  it("opens the thread of the decision about the initiative", () => {
    const index = decisionIndex(brief([decision()]));
    expect(attentionLink(row(), index, hrefs)).toEqual({
      href: "/inbox/inbox%3Areview%3A1",
      title: "Pick the launch region",
      thread: true,
    });
  });

  it("finds a decision that blocks a child", () => {
    const index = decisionIndex(
      brief([
        decision({
          subject: { ref: "card:other" },
          blocks: [{ ref: "card:child" }],
        }),
      ]),
    );
    const r = row({
      rollup: { total: 1, byState: {}, children: [{ ref: "card:child" }] },
    });
    expect(attentionLink(r, index, hrefs).href).toBe(
      "/inbox/inbox%3Areview%3A1",
    );
  });

  it("falls back to the initiative's open decisions", () => {
    expect(attentionLink(row(), decisionIndex(brief([])), hrefs)).toEqual({
      href: "/initiatives/launch#initiative-decisions",
      title: "Open decisions on this initiative",
      thread: false,
    });
  });
});

describe("Watch blocked links", () => {
  const index = decisionIndex(brief([decision()]));
  const props = {
    rows: [row()],
    now: NOW,
    hrefFor: (ref) => `/i/${ref}`,
    decideHref: (r) => attentionLink(r, index, hrefs).href,
    attentionFor: (r) => attentionLink(r, index, hrefs),
  };
  afterEach(cleanup);

  it("links Blocked and 'waiting on N answers' to the blocking thread", () => {
    const { container } = render(InitiativeRollupList, props);
    const links = [...container.querySelectorAll("[data-blocking-link]")];
    expect(links.map((a) => a.textContent.trim())).toEqual([
      "waiting on 2 answers",
      "Blocked",
    ]);
    for (const a of links) {
      expect(a.tagName).toBe("A");
      expect(a.getAttribute("href")).toBe("/inbox/inbox%3Areview%3A1");
      expect(a.getAttribute("title")).toBe("Pick the launch region");
    }
  });

  it("keeps plain text when no link builder is given", () => {
    const { container } = render(InitiativeRollupList, {
      ...props,
      attentionFor: null,
    });
    expect(container.querySelector("[data-blocking-link]")).toBeNull();
    expect(container.querySelector("[data-rollup-status]").tagName).not.toBe(
      "A",
    );
  });
});
