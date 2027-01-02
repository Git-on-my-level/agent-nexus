import { test, expect } from "./desk.js";

// Draw two distinguishable screenshots without committing binary fixtures.
async function picture(page, color, text) {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.setContent(
    `<body style="margin:0;background:${color};font:64px sans-serif">${text}`,
  );
  return page.screenshot();
}

const title = "Ship the new settings page?";
const row = (page) =>
  page
    .getByRole("list", { name: "Thread list" })
    .getByRole("listitem")
    .filter({ hasText: title });

test("reviews images and seals a verdict for every checklist item", async ({
  page,
  context,
  desk,
}) => {
  const canvas = await context.newPage();
  const before = await desk.upload(await picture(canvas, "#f3d9b1", "Old"));
  const after = await desk.upload(await picture(canvas, "#b9dcd0", "New"));
  await canvas.close();
  const { thread_id } = await desk.ask({
    title,
    situation: "Three changes are ready.",
    attachments: [
      { id: before, caption: "Current page", role: "before" },
      { id: after, caption: "Proposed page", role: "after" },
    ],
    items: [
      { id: "layout", label: "New layout", recommended: "approve" },
      {
        id: "copy",
        label: "Shorter copy",
        detail: "Removes the intro paragraph.",
        consequence: "Help links move to the footer.",
        recommended: "defer",
      },
      { id: "theme", label: "Dark theme" },
    ],
  });
  await desk.open();
  await expect(row(page)).toBeVisible();

  const thumb = page.getByRole("button", { name: "Open Before: Current page" });
  const natural = (locator) => locator.evaluate((img) => img.naturalWidth);
  await expect.poll(() => natural(thumb.locator("img"))).toBe(1440);
  await page.getByRole("button", { name: "Compare side by side" }).click();
  await expect(page.locator('[data-attachment-view="compare"] img')).toHaveCount(2);

  await thumb.click();
  const lightbox = page.getByRole("dialog");
  await expect(lightbox).toHaveAccessibleName("Before: Current page");
  const box = await lightbox.boundingBox();
  expect(box).toMatchObject({ x: 0, y: 0, width: 1440, height: 900 });
  await page.keyboard.press("ArrowRight");
  await expect(lightbox).toHaveAccessibleName("After: Proposed page");
  await page.getByRole("button", { name: "Full size" }).click();
  const shownAt = await lightbox.locator("img").boundingBox();
  expect(shownAt.width).toBe(1440);
  // Inbox shortcuts stay quiet while the lightbox is open.
  await page.keyboard.press("e");
  await page.keyboard.press("Escape");
  await expect(lightbox).toHaveCount(0);
  await expect(thumb).toBeFocused();
  await expect(row(page)).toBeVisible();

  await page.getByRole("button", { name: "Apply recommended" }).click();
  await expect(
    page.getByRole("button", { name: "Submit verdicts (2/3)" }),
  ).toBeDisabled();
  await page
    .getByRole("radiogroup", { name: "Dark theme" })
    .getByRole("radio", { name: "Reject" })
    .click();
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/open.png` });
  await page.setViewportSize({ width: 390, height: 844 });
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/mobile.png` });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole("button", { name: "Submit verdicts (3/3)" }).click();
  await expect(row(page)).toHaveCount(0);

  await page
    .getByRole("navigation", { name: "Inbox", exact: true })
    .getByRole("button", { name: /^Done\b/ })
    .click();
  await row(page).click();
  await expect(page.locator("[data-sealed-verdict]")).toHaveText([
    "Approved",
    "Deferred",
    "Rejected",
  ]);
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/done.png` });
  const { events } = await desk.api("events?after=0");
  expect(events).toMatchObject([
    {
      thread_id,
      kind: "decide",
      answer: {
        response_text:
          "Approved 1/3: layout; Rejected: theme; Deferred: copy",
        item_verdicts: { layout: "approve", copy: "defer", theme: "reject" },
      },
    },
  ]);
});
