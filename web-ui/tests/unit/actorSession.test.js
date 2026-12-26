import { get } from "svelte/store";
import { afterEach, describe, expect, it } from "vitest";

import {
  ACTOR_STORAGE_KEY,
  actorDirectoryIncomplete,
  actorRegistry,
  actorStorageKey,
  buildActorCreatePayload,
  chooseActor,
  initializeActorSession,
  lookupActorDisplayName,
  loadStoredActorId,
  principalDirectoryIncomplete,
  principalRegistry,
  replaceActorRegistry,
  replacePrincipalRegistry,
  saveSelectedActorId,
  selectedActorId,
  setActorDirectoryIncomplete,
  setPrincipalDirectoryIncomplete,
  shouldShowActorGate,
} from "../../src/lib/actorSession.js";
import { setCurrentWorkspaceSlug } from "../../src/lib/workspaceContext.js";

function createMemoryStorage() {
  const data = new Map();

  return {
    getItem(key) {
      return data.has(key) ? data.get(key) : null;
    },
    setItem(key, value) {
      data.set(key, String(value));
    },
    removeItem(key) {
      data.delete(key);
    },
  };
}

afterEach(() => {
  setCurrentWorkspaceSlug("");
  replacePrincipalRegistry([]);
  replaceActorRegistry([]);
});

describe("actor session / gate logic", () => {
  it("decides gate visibility from readiness + actor selection", () => {
    expect(shouldShowActorGate(false, "")).toBe(false);
    expect(shouldShowActorGate(true, "")).toBe(true);
    expect(shouldShowActorGate(true, "actor-123")).toBe(false);
  });

  it("persists and restores selected actor id", () => {
    const storage = createMemoryStorage();
    const workspaceSlug = "local";
    const storageKey = actorStorageKey(workspaceSlug);

    expect(loadStoredActorId(storage, workspaceSlug)).toBe("");
    expect(saveSelectedActorId("actor-123", storage, workspaceSlug)).toBe(
      "actor-123",
    );
    expect(loadStoredActorId(storage, workspaceSlug)).toBe("actor-123");

    expect(chooseActor("actor-789", storage, workspaceSlug)).toBe("actor-789");
    expect(storage.getItem(storageKey)).toBe("actor-789");
    expect(storage.getItem(ACTOR_STORAGE_KEY)).toBe(null);

    expect(initializeActorSession(storage, workspaceSlug)).toBe("actor-789");
  });

  it("does not persist reserved system actor ids as the selected operator", () => {
    const storage = createMemoryStorage();
    const workspaceSlug = "local";

    saveSelectedActorId("actor-123", storage, workspaceSlug);
    expect(chooseActor("system", storage, workspaceSlug)).toBe("");
    expect(storage.getItem(actorStorageKey(workspaceSlug))).toBe(null);

    saveSelectedActorId("actor-123", storage, workspaceSlug);
    expect(chooseActor("anx-core", storage, workspaceSlug)).toBe("");
    expect(storage.getItem(actorStorageKey(workspaceSlug))).toBe(null);
  });

  it("builds actor create payload for POST /actors", () => {
    expect(
      buildActorCreatePayload({
        id: "actor-alex",
        displayName: "Alex",
        tags: ["human"],
        createdAt: "2026-03-04T00:00:00.000Z",
      }),
    ).toEqual({
      actor: {
        id: "actor-alex",
        display_name: "Alex",
        tags: ["human"],
        created_at: "2026-03-04T00:00:00.000Z",
      },
    });
  });

  it("prefers a real display name, then the principal username", () => {
    replacePrincipalRegistry([
      {
        agent_id: "agent-26",
        actor_id: "actor-hermes",
        username: "worker-a",
      },
    ]);

    // A name the actors API knows beats a login handle everywhere the UI
    // shows a person or agent.
    expect(
      lookupActorDisplayName("actor-hermes", [
        { id: "actor-hermes", display_name: "Hermes Operator" },
      ]),
    ).toBe("Hermes Operator");
    // Without an actor record the username is the best label we have.
    expect(lookupActorDisplayName("actor-hermes", [])).toBe("worker-a");
    expect(lookupActorDisplayName("agent-26", [])).toBe("worker-a");
    expect(
      lookupActorDisplayName("actor-human", [
        { id: "actor-human", display_name: "Ops Lead" },
      ]),
    ).toBe("Ops Lead");
  });

  it("does not surface synthetic external handles as display names", () => {
    const extId =
      "external.ed7d6ef6e8618d9330f59f88ab647a1c06194cc43b774a2ab78d4d";
    replacePrincipalRegistry([
      {
        agent_id: "agent_ext_abc",
        actor_id: "actor_ext_def",
        username: extId,
        auth_method: "external_grant",
      },
    ]);
    expect(lookupActorDisplayName(extId, [])).toBe("External user");
    expect(
      lookupActorDisplayName(extId, [{ id: extId, display_name: "Pat" }]),
    ).toBe("Pat");
  });

  it("does not overwrite active workspace live stores when another workspace updates", () => {
    const storage = createMemoryStorage();
    setCurrentWorkspaceSlug("ws-active");
    chooseActor("actor-active", storage, "ws-active");
    replaceActorRegistry(
      [{ id: "actor-active", display_name: "Active User" }],
      "ws-active",
    );
    replacePrincipalRegistry(
      [{ actor_id: "actor-active", username: "active" }],
      "ws-active",
    );
    setActorDirectoryIncomplete(false, "ws-active");
    setPrincipalDirectoryIncomplete(false, "ws-active");

    // A late background update for a non-active workspace must update its own
    // cached slot without clobbering the currently viewed workspace's stores.
    chooseActor("actor-stale", storage, "ws-stale");
    replaceActorRegistry(
      [{ id: "actor-stale", display_name: "Stale User" }],
      "ws-stale",
    );
    replacePrincipalRegistry(
      [{ actor_id: "actor-stale", username: "stale" }],
      "ws-stale",
    );
    setActorDirectoryIncomplete(true, "ws-stale");
    setPrincipalDirectoryIncomplete(true, "ws-stale");

    expect(get(selectedActorId)).toBe("actor-active");
    expect(get(actorRegistry)).toEqual([
      { id: "actor-active", display_name: "Active User" },
    ]);
    expect(get(principalRegistry)).toEqual([
      { actor_id: "actor-active", username: "active" },
    ]);
    expect(get(actorDirectoryIncomplete)).toBe(false);
    expect(get(principalDirectoryIncomplete)).toBe(false);

    // Switching to ws-stale later exposes its cached state cleanly.
    setCurrentWorkspaceSlug("ws-stale");
    expect(get(selectedActorId)).toBe("actor-stale");
    expect(get(actorRegistry)).toEqual([
      { id: "actor-stale", display_name: "Stale User" },
    ]);
    expect(get(actorDirectoryIncomplete)).toBe(true);
    expect(get(principalDirectoryIncomplete)).toBe(true);
  });
});
