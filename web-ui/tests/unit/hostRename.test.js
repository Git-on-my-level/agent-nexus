// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";
import { writable } from "svelte/store";
import {
  clearPrincipalLocalWork,
  loadLocalWork,
} from "../../src/lib/localWorkStore.js";

vi.mock("$lib/localWorkScope.js", () => ({
  localWorkScope: writable(
    JSON.stringify(["org", "workspace", "human", "actor"]),
  ),
  canUseLocalWorkScope: () => true,
}));
vi.mock("$lib/hostBridgeStatus.js", async (original) => ({
  ...(await original()),
  observeHostBridge: () => () => {},
}));
import HostCard from "../../src/lib/components/access/HostCard.svelte";

const scope = JSON.stringify(["org", "workspace", "human", "actor"]);
const host = {
  id: "host-one",
  slug: "workstation-pro-local",
  display_name: "workstation-pro-local",
  excluded_names: [],
};
const target = "host:host-one:rename";
const label = "Display name for workstation-pro-local";

afterEach(async () => {
  cleanup();
  vi.restoreAllMocks();
  await clearPrincipalLocalWork(scope, { broadcast: false });
});

async function openRename(props = {}) {
  const view = render(HostCard, { host, canManage: true, ...props });
  await fireEvent.click(await screen.findByRole("button", { name: "Rename" }));
  const save = await screen.findByRole("button", { name: "Save name" });
  return { view, save };
}

it("renames a machine and clears the confirmed draft", async () => {
  const onrename = vi.fn(async () => {});
  const { save } = await openRename({ onrename });
  await fireEvent.input(screen.getByLabelText(label), {
    target: { value: "  build-box " },
  });
  await waitFor(() => expect(save.disabled).toBe(false));
  await fireEvent.submit(screen.getByLabelText(label).closest("form"));
  await waitFor(() => expect(onrename).toHaveBeenCalledTimes(1));
  expect(onrename.mock.calls[0][1]).toBe("  build-box ");
  await waitFor(() => expect(screen.queryByLabelText(label)).toBeNull());
  expect(await loadLocalWork(scope, "draft", target)).toBeNull();
});

it("keeps the typed name when the rename is not confirmed", async () => {
  const onrename = vi.fn(async () => {
    throw new Error("busy");
  });
  await openRename({ onrename });
  await fireEvent.input(screen.getByLabelText(label), {
    target: { value: "build-box" },
  });
  await fireEvent.submit(screen.getByLabelText(label).closest("form"));
  await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
  expect(screen.getByLabelText(label).value).toBe("build-box");
  expect(await loadLocalWork(scope, "draft", target)).toEqual({
    name: "build-box",
  });
});

it("offers the slug back once a friendly name is set", async () => {
  const onrename = vi.fn(async () => {});
  render(HostCard, {
    host: { ...host, display_name: "build-box" },
    canManage: true,
    onrename,
  });
  expect(screen.getAllByText("build-box").length).toBeGreaterThan(0);
  await fireEvent.click(await screen.findByRole("button", { name: "Rename" }));
  const reset = await screen.findByRole("button", {
    name: "Use workstation-pro-local",
  });
  await waitFor(() => expect(reset.disabled).toBe(false));
  await fireEvent.click(reset);
  await waitFor(() => expect(onrename).toHaveBeenCalledTimes(1));
  expect(onrename.mock.calls[0][1]).toBe("");
});
