// @vitest-environment jsdom
import { describe, expect, it } from "vitest";

import {
  isTextEntryTarget,
  otherDialogOpen,
} from "../../src/lib/keyboardTarget.js";

describe("keyboard targets", () => {
  it("treats a text field as typing and a checkbox as the page", () => {
    const textarea = document.createElement("textarea");
    const checkbox = document.createElement("input");
    checkbox.setAttribute("type", "checkbox");
    expect(isTextEntryTarget(textarea)).toBe(true);
    expect(isTextEntryTarget(checkbox)).toBe(false);
    expect(isTextEntryTarget(null)).toBe(false);
  });

  it("sees another open dialog, and not the caller's own", () => {
    const own = document.createElement("div");
    own.setAttribute("aria-modal", "true");
    document.body.append(own);
    expect(otherDialogOpen()).toBe(true);
    expect(otherDialogOpen(own)).toBe(false);
    own.remove();
    expect(otherDialogOpen()).toBe(false);
  });
});
