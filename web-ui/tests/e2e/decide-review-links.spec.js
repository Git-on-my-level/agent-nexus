import { expect, test } from "@playwright/test";
import path from "node:path";
import brief from "../../../contracts/fixtures/brief/brief.v1.json" with { type: "json" };
import asks from "../../../contracts/reviewlinks/testdata/asks.json" with { type: "json" };

const actor = "actor-decide-review-links";
const list = "/o/local/w/local/decide";
const fixture = asks[0];
const ask = {
  ...brief.decisions.find((decision) => decision.inbox_item_id === "ask-91"),
  ...fixture,
  situation:
    fixture.situation + " See example/checkout#41 for the receipt change.",
};

test("Review links are visible on the Decide pane and ask permalink", async ({
  page,
  context,
}, testInfo) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await context.addInitScript((actorID) => {
    localStorage.setItem("anx_ui_actor_id:local", actorID);
    localStorage.setItem("workspaceTourSeen.local", "1");
  }, actor);
  await context.route(/\/actors(?:\?.*)?$/, (route) =>
    route.fulfill({
      json: {
        actors: [{ id: actor, display_name: "Reader", tags: ["human"] }],
      },
    }),
  );
  await context.route(
    /\/(?:stream\/(?:events|inbox)|inbox\/stream)(?:\?.*)?$/,
    (route) => route.fulfill({ contentType: "text/event-stream", body: "" }),
  );
  const decision = {
    ...ask,
    created_at: new Date(Date.now() - 3600000).toISOString(),
    decide_by: new Date(Date.now() + 86400000).toISOString(),
  };
  await context.route(
    (url) => url.pathname === "/brief",
    (route) =>
      route.fulfill({
        json: {
          ...brief,
          generated_at: new Date().toISOString(),
          decisions: [decision],
        },
      }),
  );
  await context.route(
    (url) => url.pathname === "/brief/decisions/ask-91",
    (route) => route.fulfill({ json: { decision } }),
  );

  const shotDir = process.env.REVIEW_LINK_SHOTS;
  const label = process.env.REVIEW_LINK_BASELINE === "1" ? "before" : "after";
  for (const [suffix, url] of [
    ["list", `${list}?item=ask-91`],
    ["detail", `${list}/ask-91`],
  ]) {
    await page.goto(url);
    const card = page.locator(
      "[data-variant='pane']:visible, [data-variant='full']:visible",
    );
    await expect(card.getByText(ask.title, { exact: true })).toBeVisible();
    const copy = card.locator("[data-decision-presentation]");
    await expect(copy.locator("details")).not.toHaveAttribute("open", "");
    if (label === "after") {
      const links = card.getByRole("list", { name: "Review links" });
      expect(
        await links.evaluate((el) =>
          Boolean(
            el
              .closest("article")
              .querySelector("[data-decision-presentation]")
              .compareDocumentPosition(el) & Node.DOCUMENT_POSITION_PRECEDING,
          ),
        ),
      ).toBe(true);
      for (const entry of fixture.evidence) {
        const link = links.getByRole("link", { name: entry.label });
        await expect(link).toBeVisible();
        await expect(link).toHaveAttribute("href", entry.url);
        await expect(link).toHaveAttribute("target", "_blank");
        await expect(link).toHaveAttribute("rel", "noopener noreferrer");
      }
      await expect(
        copy.getByRole("link", { name: "example/checkout#41" }),
      ).toBeVisible();
    }
    if (shotDir) {
      await page.screenshot({
        path: path.join(shotDir, `${label}-${suffix}.png`),
        fullPage: true,
      });
    } else {
      await testInfo.attach(`${label}-${suffix}`, {
        body: await page.screenshot({ fullPage: true }),
        contentType: "image/png",
      });
    }
  }
});
