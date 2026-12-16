import { parseAgentIdentity } from "./agentIdentity.js";

/**
 * Says, before the reader picks, when no live agent will act on the answer.
 * An owner that is offline, or only answers on its next check-in (no live
 * bridge and no standing webhook), gets the decision recorded and nothing
 * else for now. A Core action runs itself, so it never needs the notice.
 *
 * @param {any} entry the open proposal
 * @param {any} owner the thread's owning agent (`owner_agent`)
 * @returns {{ state: string, tone: string, text: string } | null}
 */
export function followThroughNotice(entry, owner) {
  if (!entry || !owner || entry.execution_mode === "core_action") return null;
  const name = parseAgentIdentity(owner).name || "The agent";
  if (owner.wake_state === "offline")
    return {
      state: "offline",
      tone: "warn",
      text: "No live agent connected — answering records your decision only; no automated follow-through will run.",
    };
  if (owner.wake_state === "answer_only")
    return {
      state: "answer_only",
      tone: "",
      text: `No live agent connected — answering records your decision; ${name} reads it on its next check-in, and nothing runs automatically until then.`,
    };
  return null;
}
