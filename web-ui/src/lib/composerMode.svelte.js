import { SvelteMap } from "svelte/reactivity";
import { DEFAULT_RETURN_AFTER } from "./inboxFollowUp.js";

/**
 * Per-thread composer choices on a Desk ask whose agent reads replies: send
 * a follow-up or keep a note, and when an unanswered follow-up comes back.
 * They live outside the composer so Undo or Edit can put a note back as one.
 */
const notes = new SvelteMap();
const returns = new SvelteMap();

export const isNoteMode = (rowKey) => notes.get(rowKey) === true;
export const setNoteMode = (rowKey, on) => {
  if (on) notes.set(rowKey, true);
  else notes.delete(rowKey);
};

export const returnAfter = (rowKey) =>
  returns.get(rowKey) ?? DEFAULT_RETURN_AFTER;
export const setReturnAfter = (rowKey, seconds) => returns.set(rowKey, seconds);
