// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, expect, it } from "vitest";
import ReviewLinks from "$lib/components/decide/ReviewLinks.svelte";
import LinkedAskText from "$lib/components/decide/LinkedAskText.svelte";
import { ICONS } from "$lib/icons.js";
import {
  effectiveReviewLinks,
  linkifyReviewText,
  needsReview,
} from "$lib/reviewLinks.js";
import examples from "../../../contracts/reviewlinks/testdata/asks.json";

afterEach(cleanup);

it("backfills the shared anonymized fixtures", () => {
  expect(examples.map((ask) => effectiveReviewLinks(ask).length)).toEqual([
    2, 2, 2, 1, 1, 0, 0,
  ]);
  expect(examples.map(needsReview)).toEqual([
    true,
    true,
    true,
    true,
    true,
    true,
    false,
  ]);
  expect(
    effectiveReviewLinks(examples[0]).map(({ label, kind }) => [label, kind]),
  ).toEqual([
    ["Receipt gate PR", "pr"],
    ["Renewal gate PR", "pr"],
  ]);
});

it.each([
  ["review", "Review the mockup?", true],
  ["escalate", "Approve the build?", true],
  [" REVIEW ", "Review the mockup?", true],
  ["review", "Review last week's costs?", false],
  ["escalate", "Who owns this incident?", false],
  ["custom", "Approve the preview?", true],
])("classifies %s with title %s", (kind, title, expected) => {
  expect(needsReview({ kind, title })).toBe(expected);
});

it("honors server links and resolves legacy workspace cards without guessing a repository", () => {
  expect(
    effectiveReviewLinks({
      title: "Review example/widgets#4?",
      review_links: [
        { label: "Preview", url: "https://example.org/build", kind: "preview" },
      ],
    }),
  ).toEqual([
    { label: "Preview", url: "https://example.org/build", kind: "preview" },
  ]);
  expect(
    effectiveReviewLinks(
      {
        title: "Review PR #7 and widget#8?",
        subject_ref: "card:widgets",
        related_refs: ["card:widgets", "card:layout"],
        related_cards: [{ ref: "card:widgets", title: "Widget release" }],
      },
      "acme",
      "team",
    ),
  ).toEqual([
    {
      label: "Widget release",
      url: "/o/acme/w/team/initiatives/card%3Awidgets",
      kind: "card",
    },
    {
      label: "card:layout",
      url: "/o/acme/w/team/initiatives/card%3Alayout",
      kind: "card",
    },
  ]);
  expect(
    effectiveReviewLinks({
      title: "Ship example/client#13 and example/server#14?",
      details: "Review PR #15 too.",
    }),
  ).toHaveLength(2);
  expect(
    needsReview({
      title: "Approve the preview?",
      requestedBy: { kind: "human" },
    }),
  ).toBe(false);
});

it("uses safe new-tab chips, keeps the full URL in the tooltip and shows missing state", async () => {
  const url = "https://github.com/example/checkout/pull/41";
  const { container, getByRole, rerender } = render(ReviewLinks, {
    links: [
      { kind: "pr", url, label: "Receipt gate PR" },
      {
        kind: "card",
        url: "/o/acme/w/team/initiatives/card%3Aapproval",
        label: "Review task",
      },
      { kind: "link", url: "javascript:alert(1)", label: "Unsafe" },
      { kind: "link", url: "https://user@example.org", label: "Credentials" },
      { kind: "link", url: "/o/%2e%2e/access", label: "Outside workspace" },
    ],
  });
  const link = getByRole("link", { name: "Receipt gate PR" });
  expect(link.getAttribute("href")).toBe(url);
  expect(link.getAttribute("title")).toBe(url);
  expect(link.getAttribute("target")).toBe("_blank");
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  expect(container.querySelectorAll("a")).toHaveLength(2);
  await rerender({ links: [], missing: true });
  expect(container.textContent).toContain("No review link attached");
});

it("preserves punctuation and escapes prose while linkifying explicit PR references and URLs", () => {
  const text =
    "Compare example/checkout#41 (https://example.org/a(b)), widget#42 and <script>.";
  const tokens = linkifyReviewText(text);
  expect(tokens.map((token) => token.text).join("")).toBe(text);
  const { container, getByRole } = render(LinkedAskText, { text });
  const pr = getByRole("link", { name: "example/checkout#41" });
  expect(pr.getAttribute("href")).toBe(
    "https://github.com/example/checkout/pull/41",
  );
  expect(pr.getAttribute("target")).toBe("_blank");
  expect(pr.getAttribute("rel")).toBe("noopener noreferrer");
  expect(getByRole("link", { name: "https://example.org/a(b)" }).href).toBe(
    "https://example.org/a(b)",
  );
  expect(container.querySelector("script")).toBeNull();
  expect(container.querySelectorAll("a")).toHaveLength(2);
});

it("ships glyph paths for card and document review chips", () => {
  expect(ICONS.card?.d).toBeTruthy();
  expect(ICONS.docs?.d).toBeTruthy();
});
