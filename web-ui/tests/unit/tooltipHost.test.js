// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { tick } from "svelte";
import { afterEach, expect, it } from "vitest";
import TooltipHost from "$lib/components/TooltipHost.svelte";
import { hideTooltip, tooltip } from "$lib/actions/tooltip.js";

afterEach(() => {
  hideTooltip();
  cleanup();
});

it("draws the tip for the focused trigger and closes it on scroll", async () => {
  const { container } = render(TooltipHost);
  const trigger = document.createElement("button");
  document.body.append(trigger);
  const action = tooltip(trigger, "Dark appearance");
  const layer = () => container.querySelector('[role="tooltip"]');

  expect(layer()).toBeNull();
  trigger.dispatchEvent(new Event("focusin"));
  await tick();
  expect(layer().textContent.trim()).toBe("Dark appearance");
  window.dispatchEvent(new Event("scroll"));
  await tick();
  expect(layer()).toBeNull();
  action.destroy();
  trigger.remove();
});
