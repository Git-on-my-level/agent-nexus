/**
 * Deterministic Watch seed for the UI state matrix: the contract's
 * `brief.v1` fixture (stamped fresh), one initiative's `work.get` for the
 * inline row details, and empty dashboards / pins.
 */

import brief from "../../../../contracts/fixtures/brief/brief.v1.json" with { type: "json" };

export const WATCH_PATH = "/o/local/w/local/watch";

const json = (route, status, body) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

export function briefBody(overrides = {}) {
  return { ...brief, generated_at: new Date().toISOString(), ...overrides };
}

export const EMPTY_BRIEF = {
  initiatives: [],
  loops: [],
  daily_digest: [],
  initiative_changes: [],
  initiative_budget: { count: 0, target: 5, truncated: false },
  over_target: null,
};

const OBSERVABILITY = {
  ref: "card:observability",
  id: "observability",
  title: "Observability",
  phase: "in_progress",
  owner: "actor-operator",
  plan: {
    steps: [
      { id: "image", title: "Bake the base image" },
      { id: "enroll", title: "Enroll build-node-01", after: ["image"] },
    ],
  },
  plan_state: { next_steps: ["image"], critical_path: ["image"] },
  summary: { status: { state: "moving", label: "Moving", reason: "" } },
};

/**
 * Shared workspace mock plus Watch's reads. `api.brief` (body),
 * `api.fail.brief` and `api.hold.brief` / `api.hold.work` drive the states.
 *
 * @param {import("@playwright/test").Page} page
 */
export async function installWatchApi(page, installWorkspaceApi) {
  const api = await installWorkspaceApi(page);
  api.brief = briefBody();
  await page.route(
    (url) => url.pathname === "/brief",
    async (route) => {
      api.calls.push({ name: "brief" });
      if (api.hold.brief) await api.hold.brief.promise;
      if (api.fail.brief)
        // A gateway timeout with an upstream body the UI must never show.
        return json(route, 524, { upstream: "upstream-gateway-error-body" });
      return json(route, 200, api.brief);
    },
  );
  await page.route(
    /\/work\/card(?:%3A|:)observability(?:\?|$)/,
    async (route) => {
      api.calls.push({ name: "work:observability" });
      if (api.hold.work) await api.hold.work.promise;
      return json(route, 200, { work: OBSERVABILITY });
    },
  );
  await page.route(/\/workspace\/dashboard\/reports(?:\?|$)/, (route) =>
    json(route, 200, { reports: [], has_more: false }),
  );
  await page.route(/\/workspace\/dashboard\/pins(?:\?|$)/, (route) =>
    json(route, 200, { pins: [] }),
  );
  return api;
}
