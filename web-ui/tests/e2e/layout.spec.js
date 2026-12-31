import { test, expect, proposal } from "./desk.js";

async function openRichCard(page, desk) {
  const id = "build-" + "a7b3".repeat(25);
  await desk.ask({
    ...proposal,
    body: [
      "The **preflight** covered every target region.",
      "- Check the preview\n- Verify the recovery plan",
      "Compare the deployed artifact with the following identifier: " + id,
    ].join("\n\n"),
    impact: "Affects all active workspaces.",
    why: "Limits the initial audience.",
    expires_at: new Date(Date.now() + 86_400_000).toISOString(),
    if_no_answer: "Keep the current release.",
  });
  await desk.open();
  if (page.viewportSize().width < 760) {
    await page.getByRole("listitem").getByRole("button").click();
  }
  await expect(
    page.getByRole("heading", { level: 1, name: proposal.title }),
  ).toBeVisible();
  const card = page.getByRole("region", { name: "Proposal" });
  await expect(card.getByText(proposal.situation)).toBeVisible();
  await expect(card.getByText(/^Expires /)).toBeVisible();
  await expect(
    card.getByText("If no one answers: Keep the current release."),
  ).toBeVisible();
  await expect(card.getByRole("radio")).toHaveCount(3);
  for (const { label, consequence } of proposal.options) {
    await expect(
      card.getByRole("radio", { name: new RegExp(label) }),
    ).toContainText(consequence);
  }
  await expect(
    card.getByRole("radio", { name: /Start a canary.*Recommended/ }),
  ).toContainText("Limits the initial audience.");
  await card.getByText("Details", { exact: true }).click();
  await expect(card.locator("strong")).toHaveText("preflight");
  await expect(card.getByRole("listitem")).toHaveText([
    "Check the preview",
    "Verify the recovery plan",
  ]);
  await expect(card.getByText(id)).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  return card;
}

async function checkLayout(card) {
  // Check nested scroll containers too. The page can hide a clipped reader.
  const overflow = await card.evaluate((card) => {
    const boxes = [
      document.documentElement,
      card,
      ...card.querySelectorAll("details, article, [role=radio]"),
    ];
    for (let p = card.parentElement; p; p = p.parentElement) {
      if (p.scrollHeight > p.clientHeight) boxes.push(p);
    }
    return boxes
      .filter((el) => el.scrollWidth > el.clientWidth)
      .map((el) => [el.tagName, el.className, el.scrollWidth, el.clientWidth]);
  });
  expect(overflow).toEqual([]);
  const rects = await card
    .getByRole("radio")
    .evaluateAll((options) =>
      options.map((option) => option.getBoundingClientRect().toJSON()),
    );
  for (const [i, rect] of rects.entries()) {
    expect(rect.left).toBeGreaterThanOrEqual(0);
    expect(rect.right).toBeLessThanOrEqual(card.page().viewportSize().width);
    expect(rect.height).toBeGreaterThanOrEqual(44);
    if (i) expect(rect.top).toBeGreaterThanOrEqual(rects[i - 1].bottom);
  }
}

test("rich proposal stays readable across desktop theme changes", async ({
  page,
  desk,
}) => {
  const card = await openRichCard(page, desk);
  const root = page.locator("html");
  const palette = () =>
    card.evaluate((el) => ({
      text: getComputedStyle(el).color,
      surface: getComputedStyle(el.closest("main")).backgroundColor,
    }));
  await expect(root).toHaveAttribute("data-theme", "light");
  const light = await palette();
  await checkLayout(card);
  await page.getByRole("button", { name: "Dark appearance" }).click();
  await expect(root).toHaveAttribute("data-theme", "dark");
  await expect.poll(async () => (await palette()).text).not.toBe(light.text);
  await expect
    .poll(async () => (await palette()).surface)
    .not.toBe(light.surface);
  await checkLayout(card);
  await page.getByRole("button", { name: "Light appearance" }).click();
  await expect(root).toHaveAttribute("data-theme", "light");
  await expect.poll(palette).toEqual(light);
});

test("mobile reader wraps long details and keeps all choices reachable", async ({
  page,
  desk,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const card = await openRichCard(page, desk);
  await checkLayout(card);
  for (const option of await card.getByRole("radio").all()) {
    await option.click({ trial: true });
  }
  await page.getByRole("button", { name: "Back to Inbox" }).click();
  await expect(
    page.getByRole("listitem").filter({ hasText: proposal.title }),
  ).toBeVisible();
});
