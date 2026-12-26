import { describe, expect, it } from "vitest";

import {
  emptyConfirmModal,
  emptyMessageEventConfirmModal,
  emptyTimelineConfirmModal,
} from "../../src/lib/confirmModal.js";

describe("confirmModal helpers", () => {
  it("emptyConfirmModal returns cleared shape", () => {
    expect(emptyConfirmModal()).toEqual({
      open: false,
      action: "",
      entityId: "",
      bulkIds: null,
    });
  });

  it("emptyTimelineConfirmModal carries event fields", () => {
    expect(emptyTimelineConfirmModal()).toEqual({
      open: false,
      action: "",
      eventId: "",
      eventRawType: "",
      bulkIds: null,
    });
  });

  it("emptyMessageEventConfirmModal is minimal", () => {
    expect(emptyMessageEventConfirmModal()).toEqual({
      open: false,
      action: "",
      eventId: "",
    });
  });
});
