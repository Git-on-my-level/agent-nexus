/**
 * Where a Desk reply, note or decision leaves its thread, and the words that
 * confirm it. Before core answers, a move is shown only when the contract
 * guarantees it; afterwards the copy reads the mailbox core returned. Pure.
 */
import { parseAgentIdentity } from "./agentIdentity.js";
import { decisionOptions } from "./inboxDecisionModel.js";
import {
  agentHostLabel,
  mailboxLabel,
  openProposal,
} from "./inboxThreadModel.js";

/** Workspaces without Desk: every reply or pick waits on the agent. */
const LEGACY_SENT = Object.freeze({
  mailbox: "waiting",
  turn: "waiting_on_agent",
});
const DONE = Object.freeze({ mailbox: "done", turn: "needs_agent" });
const WAITING = Object.freeze({ mailbox: "waiting", turn: "needs_agent" });

/**
 * What a composer send does on a Desk thread:
 *   answer     a free-form ask: the text is the decision
 *   follow_up  options stay open and the agent reads replies
 *   record     options stay open and the agent reads only the decision
 *   message    no open ask
 */
export function deskReplyMode(row, entries) {
  const proposal = openProposal(entries);
  if (!proposal)
    // The thread is not loaded: never assume more than the row states.
    return !entries && row?.has_open_proposal
      ? row.supports_replies === true
        ? "follow_up"
        : "record"
      : "message";
  if (!decisionOptions(proposal).length) return "answer";
  return row?.supports_replies === true ? "follow_up" : "record";
}

/** The optimistic patch for a reply: `{ mailbox, turn }`. */
export function replyDestination({ desk, row, entries }) {
  if (!desk) return LEGACY_SENT;
  switch (deskReplyMode(row, entries)) {
    case "answer":
      return DONE;
    case "follow_up":
      return WAITING;
    default:
      return stay(row);
  }
}

/** The optimistic patch for a pick the agent (not core) acts on. */
export function decideDestination({ desk }) {
  return desk ? DONE : LEGACY_SENT;
}

function stay(row) {
  return { mailbox: row?.mailbox || "inbox", turn: row?.turn || "needs_human" };
}

/** "Moved to X." for the mailbox core returned. */
export function movedCopy(mailbox, thread = null) {
  return mailbox === "waiting" && thread?.follow_up_due_at
    ? "Moved to Waiting (returns if no reply)."
    : `Moved to ${mailboxLabel(mailbox)}.`;
}

/**
 * In-place confirmation once core has answered. `thread` is the returned
 * summary; without one nothing is claimed about where the thread is.
 * @param {{ action: string, from: string, thread?: any, agent?: any, peers?: Map<string, string> | null }} input
 */
export function sentCopy({ action, from, thread, agent, peers = null }) {
  if (action === "note")
    return { text: "Note saved. The agent was not woken.", tone: "" };
  const to = thread?.mailbox;
  if (action === "reply" && to === "inbox")
    return {
      text: thread.has_open_proposal
        ? "Reply saved — ask stays open in Inbox."
        : "Reply saved. Thread stays in Inbox.",
      tone: "",
    };
  const where = !to
    ? ""
    : to === from
      ? ` Thread stays in ${mailboxLabel(to)}.`
      : ` ${movedCopy(to, thread)}`;
  const { name } = parseAgentIdentity(agent ?? {});
  const host = agentHostLabel(agent, peers);
  const on = host ? ` on ${host}` : "";
  if (agent?.wake_state === "offline")
    return {
      text: `Queued for ${name} until ${host || "its bridge"} reconnects.${where}`,
      tone: "warn",
    };
  if (agent?.wake_state === "answer_only")
    return {
      text: `Saved for ${name}${on}, who reads it on the next check-in.${where}`,
      tone: "",
    };
  return { text: `Sent to ${name}${on}.${where}`, tone: "" };
}
