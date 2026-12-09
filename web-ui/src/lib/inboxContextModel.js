/**
 * Readable names for the Inbox's initiative drawer: actor ids resolve to
 * display names (thread participants, the agent roster, then the workspace
 * actor directory), and standing rulings read as their question and answer,
 * never as a bare `actor:…` or `ruling:…` id. Pure: callers pass the
 * directories they hold.
 */
import { parseAgentIdentity } from "./agentIdentity.js";
import { isReservedSystemActorId } from "./systemActor.js";

const text = (v) => String(v ?? "").trim();
const bare = (id) => text(id).replace(/^(?:actor|human|agent):/i, "");

/**
 * "claude_on_dev-box" -> "claude on dev-box"; "david.zhang" -> "david.zhang".
 * Never returns the typed prefix.
 */
export function humanizeActorId(id) {
  const raw = bare(id);
  if (!raw) return "";
  if (isReservedSystemActorId(raw)) return "System";
  if (/^(?:actor|agent)_ext_/i.test(raw)) return "Workspace member";
  if (/^external\./i.test(raw)) return "External user";
  return raw.replace(/_on_/g, " on ").replace(/_/g, " ");
}

/**
 * @param {unknown} value an actor id, or an actor object `{ id, display }`
 * @param {{
 *   people?: any[],
 *   lookup?: (id: string) => string,
 * }} [sources] `people`: participants and roster agents; `lookup`: a
 *   directory lookup that returns "" (or the id itself) when unknown.
 */
export function actorName(value, { people = [], lookup } = {}) {
  if (value && typeof value === "object") {
    const shown = text(value.display || value.display_name || value.name);
    if (shown && bare(shown) !== bare(value.id)) {
      return parseAgentIdentity(value).name || shown;
    }
    value = value.id ?? value.actor_id ?? "";
  }
  const id = text(value);
  if (!id) return "";
  const hit = (people ?? []).find(
    (p) => p && bare(p.id ?? p.actor_id) === bare(id),
  );
  if (hit) {
    const shown = text(hit.display || hit.display_name || hit.name);
    if (shown && bare(shown) !== bare(id))
      return hit.kind === "human" ? shown : parseAgentIdentity(hit).name;
  }
  if (typeof lookup === "function") {
    for (const key of [id, bare(id), `actor:${bare(id)}`]) {
      const name = text(lookup(key));
      if (
        name &&
        bare(name) !== bare(id) &&
        name !== "Unknown actor" &&
        !/^actor:/i.test(name)
      )
        return name;
    }
  }
  return humanizeActorId(id);
}

/**
 * A standing ruling as `{ ref, question, answer }`. The question is what an
 * ask asked; the answer is what the ruling answers for every later copy.
 */
export function rulingSummary(ruling) {
  if (typeof ruling === "string") {
    const ref = text(ruling);
    return {
      ref,
      question: ref.startsWith("ruling:") ? "" : ref,
      answer: "",
    };
  }
  const id = text(ruling?.id);
  const ref =
    text(ruling?.ref) || (id ? `ruling:${id.replace(/^ruling:/, "")}` : "");
  const question = text(
    ruling?.question ||
      ruling?.ruling_title ||
      ruling?.title ||
      ruling?.statement,
  );
  let answer = text(ruling?.answer || ruling?.body || ruling?.text);
  if (!answer && text(ruling?.kind) === "not_a_decision")
    answer = "Not a decision — filed as an FYI";
  return { ref, question, answer };
}
