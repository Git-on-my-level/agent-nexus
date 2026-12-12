// @vitest-environment jsdom
import { describe, expect, it, vi } from "vitest";
import {
  applyRestoredPromoteDraft,
  freezePromoteSubmission,
  promoteBodyKey,
  promoteSnapshot,
  startPromoteSubmission,
} from "../../src/lib/promoteRulingDraft.js";

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

/** In-memory device store standing in for localWorkStore. */
function deviceStore() {
  const records = new Map();
  return {
    records,
    persist: vi.fn(async (_scope, askRef, snapshot) => {
      records.set(askRef, JSON.parse(JSON.stringify(snapshot)));
      return true;
    }),
    clear: vi.fn(async (_scope, askRef, submitted) => {
      const latest = records.get(askRef);
      if (latest && JSON.stringify(latest) !== JSON.stringify(submitted))
        return false;
      records.delete(askRef);
      return true;
    }),
  };
}

const base = () => ({
  askRef: "event:ask-1",
  question: "Merge?",
  answer: "Answer A",
  kind: "answer",
});

describe("freezePromoteSubmission", () => {
  it("fixes the wire body, key and journal record from a private copy", () => {
    const draft = base();
    const s = freezePromoteSubmission(draft);
    draft.answer = "Answer B";
    draft.kind = "not_a_decision";
    expect(JSON.parse(s.wire)).toEqual({
      ask_ref: "event:ask-1",
      kind: "answer",
      answer: "Answer A",
      idempotency_key: s.key,
    });
    expect(s.record).toEqual({
      kind: "answer",
      answer: "Answer A",
      idempotency_key: s.key,
      body_key: s.bodyKey,
    });
    expect(Object.isFrozen(s)).toBe(true);
    expect(Object.isFrozen(s.record)).toBe(true);
    expect(Object.isFrozen(s.draft)).toBe(true);
  });
});

describe("startPromoteSubmission", () => {
  it("sends the frozen body when the draft is edited during a slow device save", async () => {
    const device = deviceStore();
    const gate = deferred();
    const persist = vi.fn(async (...args) => {
      await device.persist(...args);
      await gate.promise;
      return true;
    });
    const send = vi.fn(async () => ({ ruling: { id: "R-1" } }));
    const draft = base();
    const { submission, done } = startPromoteSubmission({
      scope: "s",
      epoch: 1,
      draft,
      send,
      persist,
      clear: device.clear,
    });
    // The journal record is written before the first await.
    expect(persist).toHaveBeenCalledTimes(1);
    expect(device.records.get("event:ask-1")).toEqual(submission.record);

    // Concurrent mid-save edit, checkpointed like the bound form does.
    draft.answer = "Answer B";
    const later = promoteSnapshot(draft, {
      idempotencyKey: submission.key,
      bodyKey: submission.bodyKey,
    });
    await device.persist("s", draft.askRef, later, 1);
    expect(send).not.toHaveBeenCalled();

    gate.resolve();
    const { result } = await done;
    expect(result.ruling.id).toBe("R-1");
    expect(send).toHaveBeenCalledTimes(1);
    expect(JSON.stringify(send.mock.calls[0][0])).toBe(submission.wire);
    expect(send.mock.calls[0][0].answer).toBe("Answer A");

    // The later edit is kept as a fresh, keyless draft and is not cleared.
    expect(device.records.get("event:ask-1")).toEqual({
      kind: "answer",
      answer: "Answer B",
      idempotency_key: "",
      body_key: "",
    });
  });

  it("clears the confirmed record when nothing changed", async () => {
    const device = deviceStore();
    const { done } = startPromoteSubmission({
      scope: "s",
      epoch: 1,
      draft: base(),
      send: async () => ({}),
      persist: device.persist,
      clear: device.clear,
    });
    await done;
    expect(device.records.has("event:ask-1")).toBe(false);
  });

  it("does not send when the form went away during the save", async () => {
    const device = deviceStore();
    const send = vi.fn();
    const { done } = startPromoteSubmission({
      scope: "s",
      draft: base(),
      send,
      alive: () => false,
      persist: device.persist,
      clear: device.clear,
    });
    expect((await done).aborted).toBe(true);
    expect(send).not.toHaveBeenCalled();
  });

  it("does not send when device persistence fails", async () => {
    const send = vi.fn();
    const { done } = startPromoteSubmission({
      scope: "s",
      draft: base(),
      send,
      persist: async () => {
        throw new Error("device storage");
      },
    });
    await expect(done).rejects.toThrow(/device storage/);
    expect(send).not.toHaveBeenCalled();
  });

  it("retries a lost response after reload with a byte-identical body and key", async () => {
    const device = deviceStore();
    const wires = [];
    const send = vi
      .fn()
      .mockImplementationOnce(async (body) => {
        wires.push(JSON.stringify(body));
        throw Object.assign(new TypeError("Failed to fetch"), {
          status: 0,
        });
      })
      .mockImplementationOnce(async (body) => {
        wires.push(JSON.stringify(body));
        return { ruling: { id: "R-1" } };
      });

    const draft = base();
    const first = startPromoteSubmission({
      scope: "s",
      epoch: 1,
      draft,
      send,
      persist: device.persist,
      clear: device.clear,
    });
    // The user keeps typing while the request is in flight, then undoes it.
    draft.answer = "Answer A, edited";
    draft.answer = "Answer A";
    await expect(first.done).rejects.toThrow(/Failed to fetch/);
    expect(device.records.get("event:ask-1")).toEqual(first.submission.record);

    // Reload: restore from the device record onto the server-derived base.
    const restored = applyRestoredPromoteDraft(
      { ...base(), answer: "server text" },
      device.records.get("event:ask-1"),
    );
    expect(restored.idempotencyKey).toBe(first.submission.key);
    expect(restored.bodyKey).toBe(promoteBodyKey(base()));

    const retry = startPromoteSubmission({
      scope: "s",
      epoch: 1,
      draft: restored.draft,
      pendingKey: restored.idempotencyKey,
      pendingBody: restored.bodyKey,
      send,
      persist: device.persist,
      clear: device.clear,
    });
    await retry.done;
    expect(retry.submission.key).toBe(first.submission.key);
    expect(wires).toHaveLength(2);
    expect(wires[0]).toBe(first.submission.wire);
    expect(wires[1]).toBe(wires[0]);
    expect(device.records.has("event:ask-1")).toBe(false);
  });

  it("mints a new key when a lost-response retry carries an edited body", async () => {
    const device = deviceStore();
    const draft = base();
    const first = startPromoteSubmission({
      scope: "s",
      draft,
      send: async () => {
        throw new TypeError("Failed to fetch");
      },
      persist: device.persist,
      clear: device.clear,
    });
    await expect(first.done).rejects.toThrow();
    draft.answer = "Answer B";
    const second = freezePromoteSubmission(
      draft,
      first.submission.key,
      first.submission.bodyKey,
    );
    expect(second.key).not.toBe(first.submission.key);
    expect(JSON.parse(second.wire).answer).toBe("Answer B");
  });
});
