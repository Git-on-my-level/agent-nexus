import { expect, test } from "@playwright/test";

const WS_HOME = "/o/local/w/local";

async function unlockShellWithActor(page, name) {
  await page.getByLabel("Display name").fill(name);
  await page.getByRole("button", { name: "Create and continue" }).click();
}

/** Tabs whose own label does not fit on one line at this viewport. */
async function crowdedBottomNavTabs(bottomNav) {
  return bottomNav.locator(".shell-bottom-nav-item").evaluateAll((els) =>
    els
      .map((el) => {
        const label = el.querySelector(":scope > .shell-bottom-nav-label");
        return {
          text: (label?.textContent || el.textContent || "")
            .replace(/\s+/g, " ")
            .trim(),
          itemOverflow: el.scrollWidth > el.clientWidth + 1,
          labelOverflow: label
            ? label.scrollWidth > label.clientWidth + 1
            : false,
          labelWrapped: label
            ? label.scrollHeight > label.clientHeight + 1 ||
              label.getClientRects().length > 1
            : false,
        };
      })
      .filter(
        (item) => item.itemOverflow || item.labelOverflow || item.labelWrapped,
      ),
  );
}

test("blocks shell with actor gate when no actor is selected", async ({
  page,
}) => {
  await page.goto(WS_HOME);

  await expect(
    page.getByRole("heading", { name: "Select Actor Identity" }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: "Inbox" })).toHaveCount(0);
});

test("registers actor, unlocks shell, and opens Inbox", async ({ page }) => {
  await page.addInitScript(() => {
    window.localStorage.setItem("workspaceTourSeen.local", "1");
  });

  await page.goto(WS_HOME);
  await page.getByLabel("Display name").fill("E2E User");
  await page.getByRole("button", { name: "Create and continue" }).click();

  await expect(page).toHaveURL(/\/o\/local\/w\/local\/inbox/);
  await expect(
    page.getByRole("heading", { name: "Inbox", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Watch", exact: true }).first(),
  ).toBeVisible();
  // Initiatives, Docs and Agents sit in the rail on every page, Inbox too.
  await expect(
    page
      .locator("[data-component='InboxRail']")
      .getByRole("link", { name: "Docs", exact: true }),
  ).toBeVisible();
});

test("workspace root routes to Inbox after activation without reloading", async ({
  page,
}) => {
  await page.addInitScript(() => {
    window.localStorage.setItem("workspaceTourSeen.local", "1");
  });

  const documents = [];
  page.on("request", (request) => {
    if (request.resourceType() === "document") documents.push(request.url());
  });

  await page.goto(`${WS_HOME}?dashboard=weekly#overview-reports`);
  await expect(page).toHaveURL(
    `${test.info().project.use.baseURL}${WS_HOME}?dashboard=weekly#overview-reports`,
  );
  await expect(page.getByLabel("Display name")).toBeVisible();
  const historyLength = await page.evaluate(() => history.length);
  await unlockShellWithActor(page, `Inbox User ${Date.now()}`);

  await expect(page).toHaveURL(
    `${test.info().project.use.baseURL}${WS_HOME}/inbox?dashboard=weekly#overview-reports`,
  );
  await expect(
    page.getByRole("heading", { name: "Inbox", exact: true }),
  ).toBeVisible();
  expect(documents).toHaveLength(1);
  expect(await page.evaluate(() => history.length)).toBe(historyLength);
});

test("mobile bottom navigation switches workspace routes", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await page.addInitScript(() => {
    window.localStorage.setItem("workspaceTourSeen.local", "1");
  });
  // Inbox hides the shell bottom bar; Watch is where that nav renders.
  await page.goto(`${WS_HOME}/watch`);
  await unlockShellWithActor(page, `Mobile User ${Date.now()}`);

  const bottomNav = page.getByRole("navigation", {
    name: "Primary navigation",
  });
  await bottomNav.getByRole("link", { name: "Watch" }).click();

  await expect(page).toHaveURL(/\/o\/local\/w\/local\/watch/);
  await expect(
    page.getByRole("heading", { name: "Watch", exact: true }),
  ).toBeVisible();

  // Search left the bottom bar: the bar carries Inbox, Watch and More.
  // Workspace search is ⌘K plus a button in each list header. Everything else
  // is one hop down in More.
  await expect(
    bottomNav.getByRole("button", { name: "Search workspace" }),
  ).toHaveCount(0);
  for (const name of ["Inbox", "Watch", "More"]) {
    await expect(bottomNav.getByRole("link", { name })).toBeVisible();
  }
  expect(await crowdedBottomNavTabs(bottomNav)).toEqual([]);

  // Inbox and Watch carry no search button; Initiatives and Docs do.
  await page.goto(`${WS_HOME}/initiatives`);
  await page.getByRole("button", { name: "Search workspace" }).click();
  await expect(
    page.getByRole("dialog", { name: "Command palette" }),
  ).toBeVisible();
});

test("Docs reaches workspace search without the sidebar", async ({ page }) => {
  // Below 1024px the sidebar that holds ⌘K is hidden, so a phone can only
  // reach workspace search through a list header.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addInitScript(() => {
    window.localStorage.setItem("workspaceTourSeen.local", "1");
  });

  await page.goto(`${WS_HOME}/docs`);
  await unlockShellWithActor(page, `Docs Search User ${Date.now()}`);

  await expect(
    page.getByRole("heading", { name: "Docs", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Search workspace" }).click();
  await expect(
    page.getByRole("dialog", { name: "Command palette" }),
  ).toBeVisible();
});

test("sidebar account menu reaches settings and sign out", async ({ page }) => {
  await page.addInitScript(() => {
    window.localStorage.setItem("workspaceTourSeen.local", "1");
  });

  // Inbox hides the shell sidebar; Watch is where that account menu renders.
  await page.goto(`${WS_HOME}/watch`);
  await unlockShellWithActor(page, `Menu User ${Date.now()}`);

  const sidebar = page.getByRole("complementary", { name: "Primary" });
  // The footer is one account row; every settings destination and the identity
  // action live in the menu it opens, not in a permanent block.
  await expect(sidebar.getByRole("link", { name: "Access" })).toHaveCount(0);

  await sidebar.getByRole("button", { expanded: false }).last().click();

  // Initiatives and Docs moved up into the rail itself.
  for (const name of ["Initiatives", "Docs", "Agents"])
    await expect(
      sidebar.getByRole("link", { name, exact: true }),
    ).toBeVisible();

  const menu = page.getByRole("menu");
  for (const name of ["Access", "Secrets", "Integrations", "Audit"]) {
    await expect(menu.getByRole("menuitem", { name })).toBeVisible();
  }
  await expect(
    menu.getByRole("menuitem", { name: /Sign out|Switch identity/ }),
  ).toBeVisible();
});
