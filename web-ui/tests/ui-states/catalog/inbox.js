/**
 * Inbox state & transition catalog: mailboxes, search/filter, loading /
 * error / retry, the reader, decisions (pick + double-submit), reply and the
 * recipient picker (same-name agents on distinct hosts, offline agents),
 * snooze / resolve / reopen, compose and the shortcuts sheet.
 */

import { expect } from "@playwright/test";

import {
  deferred,
  installWorkspaceApi,
} from "../../helpers/workspaceApiMock.js";
import { waitForAppReady } from "../../helpers/pageReady.js";
import { INBOX_PATH, installInboxApi } from "../fixtures/inbox.js";

const rows = (page) => page.locator(".thread-list-rows");
const row = (page, subject) =>
  page.locator(".thread-row-main").getByText(subject, { exact: true });
const heading = (page, subject) =>
  page.getByRole("heading", { level: 1, name: subject, exact: true });
const header = (page) => page.locator(".thread-header");
const mailbox = (page, box) =>
  page.locator(`.rail-item[data-mailbox='${box}']`);

async function openMailbox(page, box) {
  await mailbox(page, box).click();
  await expect(mailbox(page, box)).toHaveAttribute("aria-current", "page");
}

export default {
  id: "inbox",
  title: "Inbox",
  initial: "decision",
  async setup(ctx) {
    ctx.api = await installInboxApi(ctx.page, installWorkspaceApi);
    await ctx.page.goto(INBOX_PATH);
    await waitForAppReady(ctx.page);
  },
  states: {
    decision: {
      label: "Inbox with the decision thread open",
      async check({ page }) {
        await expect(heading(page, "Ship the calibration fix?")).toBeVisible();
        await expect(
          page.getByRole("radiogroup", { name: "Options" }),
        ).toBeVisible();
      },
    },
    plain: {
      label: "Inbox with a plain thread open",
      async check({ page }) {
        await expect(heading(page, "Nightly sweep summary")).toBeVisible();
      },
    },
    picked: {
      label: "Decision answered; thread moved to Waiting",
      async check({ page }) {
        await expect(
          page.getByRole("radio", { name: /^Ship it\b/ }),
        ).toHaveAttribute("aria-checked", "true");
      },
    },
    waiting: {
      label: "Waiting mailbox",
      async check({ page }) {
        await expect(page.locator(".thread-list-title h2")).toHaveText(
          "Waiting",
        );
        await expect(row(page, "Waiting on the rig")).toBeVisible();
      },
    },
    snoozed: {
      label: "Snoozed mailbox",
      async check({ page }) {
        await expect(page.locator(".thread-list-title h2")).toHaveText(
          "Snoozed",
        );
      },
    },
    done: {
      label: "Done mailbox",
      async check({ page }) {
        await expect(page.locator(".thread-list-title h2")).toHaveText("Done");
      },
    },
    noMatch: {
      label: "Search with no matches",
      async check({ page }) {
        await expect(rows(page)).toContainText("No threads match");
      },
    },
    filterMenu: {
      label: "Filter menu open",
      async check({ page }) {
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    listError: {
      label: "Thread list failed to load",
      async check({ page }) {
        await expect(page.getByText("Threads didn’t load")).toBeVisible();
        await expect(
          page.getByRole("button", { name: "Try again" }),
        ).toBeEnabled();
      },
    },
    toPicker: {
      label: "Recipient picker open",
      async check({ page }) {
        await expect(
          page.locator("[data-component='AgentPicker']"),
        ).toBeVisible();
      },
    },
    snoozeMenu: {
      label: "Snooze menu open",
      async check({ page }) {
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    resolved: {
      label: "Thread resolved, Reopen offered",
      async check({ page }) {
        await expect(
          header(page).getByRole("button", { name: "Reopen", exact: true }),
        ).toBeVisible();
      },
    },
    compose: {
      label: "New thread modal",
      async check({ page }) {
        await expect(
          page.getByRole("dialog", { name: /New thread/i }),
        ).toBeVisible();
      },
    },
    rerouteGuard: {
      label: "Owner changed mid-draft; To: stays pinned and asks",
      async check({ page }) {
        await expect(page.locator("[data-reroute-guard]")).toBeVisible();
        await expect(
          page.getByRole("button", { name: /^Recipient: codex/ }),
        ).toBeVisible();
      },
    },
    recipientKept: {
      label: "Reader kept the earlier recipient",
      async check({ page }) {
        await expect(page.locator("[data-reroute-guard]")).toHaveCount(0);
        await expect(
          page.getByRole("button", { name: /^Recipient: codex/ }),
        ).toBeVisible();
        await expect(page.getByRole("textbox", { name: "Reply" })).toHaveValue(
          "Draft for codex only.",
        );
      },
    },
    promote: {
      label: "Promote-to-ruling dialog",
      async check({ page }) {
        await expect(
          page.getByRole("dialog", { name: "Make this a standing ruling" }),
        ).toBeVisible();
      },
    },
    shortcuts: {
      label: "Keyboard shortcuts popover",
      async check({ page }) {
        await expect(
          page.locator("[data-component='ShortcutsPopover'], .shortcuts"),
        ).toBeVisible();
      },
    },
  },
  transitions: [
    {
      id: "select-plain-thread",
      from: "decision",
      to: "plain",
      async run({ page }) {
        await row(page, "Nightly sweep summary").click();
      },
      async check({ page }) {
        await expect(page).toHaveURL(/\/inbox\/t-sweep$/);
      },
    },
    {
      id: "back-to-decision",
      from: "plain",
      to: "decision",
      async run({ page }) {
        await row(page, "Ship the calibration fix?").click();
      },
    },
    {
      // Switch threads while the first detail read is still in flight: the
      // late response must not paint over the thread now selected.
      id: "stale-detail-ignored",
      from: "plain",
      to: "plain",
      async run({ page, api }) {
        const gate = deferred();
        api.hold["inboxThread:t-decision"] = gate;
        await row(page, "Ship the calibration fix?").click();
        await row(page, "Nightly sweep summary").click();
        await expect(heading(page, "Nightly sweep summary")).toBeVisible();
        delete api.hold["inboxThread:t-decision"];
        gate.resolve();
        // Give the stale response time to land.
        await page.waitForTimeout(300);
      },
      async check({ page }) {
        await expect(heading(page, "Nightly sweep summary")).toBeVisible();
        await expect(heading(page, "Ship the calibration fix?")).toHaveCount(0);
        await expect(page).toHaveURL(/\/inbox\/t-sweep$/);
      },
    },
    {
      id: "keyboard-j-k",
      from: "decision",
      to: "decision",
      async run({ page }) {
        await page.locator(".thread-row-main").first().focus();
        await page.keyboard.press("j");
        await expect(heading(page, "Nightly sweep summary")).toBeVisible();
        await page.keyboard.press("k");
      },
      async check({ page }) {
        await expect(page.locator(".thread-row-main").first()).toBeFocused();
      },
    },
    {
      id: "tab-waiting",
      from: ["decision", "plain"],
      to: "waiting",
      async run({ page }) {
        await openMailbox(page, "waiting");
      },
    },
    {
      id: "tab-snoozed",
      from: "waiting",
      to: "snoozed",
      async run({ page }) {
        await openMailbox(page, "snoozed");
      },
    },
    {
      id: "tab-done-empty",
      from: "snoozed",
      to: "done",
      async run({ page }) {
        await openMailbox(page, "done");
      },
      async check({ page }) {
        await expect(rows(page)).toContainText("Nothing resolved yet.");
      },
    },
    {
      id: "tab-inbox",
      from: ["waiting", "snoozed", "done"],
      to: "decision",
      async run({ page }) {
        await openMailbox(page, "inbox");
        await row(page, "Ship the calibration fix?").click();
      },
    },
    {
      // A cold load with the list read held shows the skeleton (and says it
      // is busy), then rows replace it with nothing left spinning.
      id: "cold-load-skeleton-then-rows",
      from: "decision",
      to: "decision",
      async run({ page, api }) {
        const gate = deferred();
        api.hold.inboxThreads = gate;
        // The open thread's own read would seed a row; hold it too.
        api.hold["inboxThread:t-decision"] = gate;
        await page.reload();
        await expect(page.locator(".skeleton-row").first()).toBeVisible();
        await expect(rows(page)).toHaveAttribute("aria-busy", "true");
        delete api.hold.inboxThreads;
        delete api.hold["inboxThread:t-decision"];
        gate.resolve();
      },
      async check({ page }) {
        await expect(page.locator(".skeleton-row")).toHaveCount(0);
      },
    },
    {
      id: "search-no-match",
      from: "decision",
      to: "noMatch",
      async run({ page }) {
        await page
          .getByRole("searchbox", { name: "Search threads" })
          .fill("zz-no-such-thread");
      },
    },
    {
      id: "clear-search",
      from: "noMatch",
      to: "decision",
      async run({ page }) {
        await page
          .getByRole("button", { name: "Clear search and filters" })
          .click();
        await expect(
          page.getByRole("searchbox", { name: "Search threads" }),
        ).toHaveValue("");
        await row(page, "Ship the calibration fix?").click();
      },
    },
    {
      id: "slash-focuses-search",
      from: "decision",
      to: "decision",
      async run({ page }) {
        // Clear focus without clicking: a corner click can land on a link.
        await page.evaluate(() => document.activeElement?.blur());
        await page.keyboard.press("/");
      },
      async check({ page }) {
        await expect(
          page.getByRole("searchbox", { name: "Search threads" }),
        ).toBeFocused();
        await page.keyboard.press("Escape");
      },
    },
    {
      id: "open-filter-menu",
      from: "decision",
      to: "filterMenu",
      async run({ page }) {
        await page.getByRole("button", { name: "Filter threads" }).click();
      },
      async check({ page }) {
        await expect(
          page.getByRole("button", { name: "Filter threads" }),
        ).toHaveAttribute("aria-expanded", "true");
      },
    },
    {
      id: "escape-filter-menu",
      from: "filterMenu",
      to: "decision",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page }) {
        await expect(page.getByRole("menu")).toHaveCount(0);
        await expect(
          page.getByRole("button", { name: "Filter threads" }),
        ).toBeFocused();
      },
    },
    {
      id: "list-fails",
      from: "decision",
      to: "listError",
      invariants: { allowConsole: [/500/] },
      async run({ page, api }) {
        api.fail.inboxThreads = { status: 500, message: "core unavailable" };
        await mailbox(page, "waiting").click();
      },
    },
    {
      id: "retry-recovers",
      from: "listError",
      to: "waiting",
      async run({ page, api }) {
        delete api.fail.inboxThreads;
        await page.getByRole("button", { name: "Try again" }).click();
      },
      async check({ page }) {
        await expect(page.getByText("Threads didn’t load")).toHaveCount(0);
      },
    },
    {
      id: "open-recipient-picker",
      from: "plain",
      to: "toPicker",
      async run({ page }) {
        await page.getByRole("button", { name: /^Recipient:/ }).click();
      },
      async check({ page }) {
        const picker = page.locator("[data-component='AgentPicker']");
        // Two agents share the name "claude": each row must say which host.
        const claudes = picker.getByRole("menuitemradio", { name: /claude/ });
        await expect(claudes).toHaveCount(2);
        // Host pills may be compacted, but must stay distinct.
        const hosts = await picker
          .locator('.picker-row[title^="claude on"] .picker-host')
          .allInnerTexts();
        expect(
          hosts.map((h) => h.trim()).filter(Boolean),
          JSON.stringify(hosts),
        ).toHaveLength(2);
        expect(new Set(hosts).size).toBe(2);
      },
    },
    {
      id: "filter-picker",
      from: "toPicker",
      to: "toPicker",
      async run({ page }) {
        const filter = page.getByRole("searchbox", { name: "Filter agents" });
        if (await filter.count()) await filter.fill("codex");
      },
      async check({ page }) {
        const filter = page.getByRole("searchbox", { name: "Filter agents" });
        if (await filter.count()) {
          await expect(
            page.getByRole("menuitemradio", { name: /claude/ }),
          ).toHaveCount(0);
          await filter.fill("");
        }
      },
    },
    {
      id: "escape-picker-restores-focus",
      from: "toPicker",
      to: "plain",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page }) {
        await expect(
          page.locator("[data-component='AgentPicker']"),
        ).toHaveCount(0);
        await expect(
          page.getByRole("button", { name: /^Recipient:/ }),
        ).toBeFocused();
      },
    },
    {
      id: "pick-other-host-claude",
      from: "toPicker",
      to: "plain",
      async run({ page }) {
        await page
          .getByRole("menuitemradio", { name: /claude/ })
          .filter({ hasText: /build-node/ })
          .click();
      },
      async check({ page }) {
        await expect(
          page.getByRole("button", { name: /^Recipient: claude/ }),
        ).toContainText(/build-node/);
      },
    },
    {
      id: "send-reply",
      from: "plain",
      to: "plain",
      async run({ page }) {
        await page
          .getByRole("textbox", { name: "Reply" })
          .fill("Looks good — keep the sweep running nightly.");
        await page.getByRole("button", { name: "Send", exact: true }).click();
      },
      async check({ page, api }) {
        await expect(
          page.getByText("Looks good — keep the sweep running nightly."),
        ).toBeVisible();
        await expect(page.getByRole("textbox", { name: "Reply" })).toHaveValue(
          "",
        );
        // A reply is held for its Undo window, then sends exactly once.
        await expect
          .poll(
            () => api.calls.filter((c) => c.name === "inbox:reply").length,
            {
              timeout: 15_000,
            },
          )
          .toBe(1);
      },
    },
    {
      // Two fast clicks on one option send one decision.
      id: "pick-double-submit",
      from: "decision",
      to: "picked",
      async run({ page }) {
        await page
          .getByRole("textbox", { name: "Reply" })
          .fill("Ship after the rig 4 rerun.");
        const option = page.getByRole("radio", { name: /^Ship it\b/ });
        await option.dblclick();
      },
      async check({ api }) {
        await expect
          .poll(() => api.calls.filter((c) => c.name === "inbox:decide").length)
          .toBe(1);
      },
    },
    {
      id: "promote-ruling-open",
      from: "picked",
      to: "promote",
      async run({ page }) {
        await page
          .getByRole("link", { name: "Promote to standing ruling" })
          .click();
      },
      async check({ page }) {
        const dialog = page.getByRole("dialog", {
          name: "Make this a standing ruling",
        });
        await expect(
          dialog.getByRole("textbox", { name: "Answer" }),
        ).toHaveValue("Ship it");
      },
    },
    {
      id: "promote-ruling-save",
      from: "promote",
      to: "picked",
      async run({ page }) {
        await page
          .getByRole("dialog", { name: "Make this a standing ruling" })
          .locator("[data-promote-submit]")
          .click();
      },
      async check({ page, api }) {
        await expect(page.getByRole("dialog")).toHaveCount(0);
        await expect(page.locator("[data-promoted]")).toBeVisible();
        expect(api.calls.filter((c) => c.name === "createRuling")).toHaveLength(
          1,
        );
      },
    },
    {
      // Another client hands a thread to a different agent while a reply is
      // half-written: the draft's recipient must not silently change.
      id: "owner-changes-mid-draft",
      from: "plain",
      to: "rerouteGuard",
      async run({ page, api }) {
        await openMailbox(page, "inbox");
        await row(page, "Rotate the signing key").click();
        await expect(heading(page, "Rotate the signing key")).toBeVisible();
        await page
          .getByRole("textbox", { name: "Reply" })
          .fill("Draft for codex only.");
        const handoff = api.inboxThreads.find(
          (t) => t.thread_id === "t-handoff",
        );
        handoff.owner_agent = api.inboxAgents.find(
          (a) => a.id === "actor:claude-build",
        );
        // Step away, let a list read pick up the new owner as a stream event
        // would, and come back to the half-written reply.
        await openMailbox(page, "waiting");
        const reads = () =>
          api.calls.filter((c) => c.name === "inboxThreads").length;
        const before = reads();
        await openMailbox(page, "inbox");
        await expect.poll(reads).toBeGreaterThan(before);
        await row(page, "Rotate the signing key").click();
      },
      async check({ page }) {
        await expect(page.getByRole("textbox", { name: "Reply" })).toHaveValue(
          "Draft for codex only.",
        );
      },
    },
    {
      id: "keep-previous-recipient",
      from: "rerouteGuard",
      to: "recipientKept",
      async run({ page }) {
        await page.locator("[data-action='keep-recipient']").click();
      },
    },
    {
      id: "compose-send",
      from: "compose",
      to: "decision",
      async run({ page }) {
        const dialog = page.getByRole("dialog", { name: /New thread/i });
        await dialog.locator("#nx-c-to").click();
        await page
          .getByRole("menuitemradio", { name: /codex/ })
          .first()
          .click();
        await dialog.getByLabel("Subject").fill("Rotate the build cache");
        await dialog
          .getByLabel("Message")
          .fill("Please rotate the cache on build-node-01.");
        await dialog.locator("[data-modal-submit]").click();
        await expect(page.getByRole("dialog")).toHaveCount(0);
        await openMailbox(page, "inbox");
        await row(page, "Ship the calibration fix?").click();
      },
      async check({ api }) {
        await expect
          .poll(
            () => api.calls.filter((c) => c.name === "inbox:compose").length,
            { timeout: 15_000 },
          )
          .toBe(1);
      },
    },
    {
      id: "open-snooze-menu",
      from: "plain",
      to: "snoozeMenu",
      async run({ page }) {
        await header(page).locator("[data-action='snooze']").click();
      },
    },
    {
      id: "snooze-thread",
      from: "snoozeMenu",
      to: "plain",
      async run({ page }) {
        await page.getByRole("menu").getByRole("menuitem").first().click();
      },
      async check({ page }) {
        await expect(page.getByText("Snoozed.", { exact: true })).toBeVisible();
        await expect(
          header(page).getByRole("button", { name: /Move to Inbox/ }),
        ).toBeVisible();
        await header(page)
          .getByRole("button", { name: /Move to Inbox/ })
          .click();
        await expect(
          header(page).locator("[data-action='snooze']"),
        ).toBeVisible();
      },
    },
    {
      id: "resolve-thread",
      from: "plain",
      to: "resolved",
      async run({ page }) {
        await header(page)
          .getByRole("button", { name: "Resolve", exact: true })
          .click();
      },
      async check({ page }) {
        await expect(page.getByText("Resolved. Moved to Done.")).toBeVisible();
      },
    },
    {
      id: "reopen-thread",
      from: "resolved",
      to: "plain",
      async run({ page }) {
        await header(page)
          .getByRole("button", { name: "Reopen", exact: true })
          .click();
      },
      async check({ page }) {
        await expect(
          header(page).getByRole("button", { name: "Resolve", exact: true }),
        ).toBeVisible();
      },
    },
    {
      id: "compose-shortcut",
      from: "decision",
      to: "compose",
      async run({ page, data }) {
        await page.locator(".thread-row-main").first().focus();
        data.opener = page.locator(".thread-row-main").first();
        await page.keyboard.press("c");
      },
      async check({ page }) {
        const dialog = page.getByRole("dialog", { name: /New thread/i });
        await expect(dialog.locator(":focus")).toHaveCount(1);
      },
    },
    {
      id: "compose-validation",
      from: "compose",
      to: "compose",
      async run({ page }) {
        const dialog = page.getByRole("dialog", { name: /New thread/i });
        await dialog.locator("[data-modal-submit]").click();
      },
      async check({ page }) {
        const dialog = page.getByRole("dialog", { name: /New thread/i });
        await expect(dialog.locator(".has-error").first()).toBeVisible();
      },
    },
    {
      id: "compose-escape",
      from: "compose",
      to: "decision",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page, data }) {
        await expect(page.getByRole("dialog")).toHaveCount(0);
        await expect(data.opener).toBeFocused();
      },
    },
    {
      id: "shortcuts-open",
      from: "decision",
      to: "shortcuts",
      async run({ page }) {
        await page.locator(".thread-row-main").first().focus();
        await page.keyboard.press("?");
      },
    },
    {
      id: "shortcuts-escape",
      from: "shortcuts",
      to: "decision",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page }) {
        await expect(
          page.locator("[data-component='ShortcutsPopover']"),
        ).toHaveCount(0);
      },
    },
  ],
};
