/**
 * Contract response outcomes for human-attention inbox items.
 */

import taxonomy from "./generated/taxonomy.json";

const asText = (value) => String(value ?? "").trim();

/**
 * Every response outcome the contract accepts, from the generated taxonomy
 * rather than a second copy of the enum.
 */
export const INBOX_RESPONSE_OUTCOMES = Object.freeze(
  (taxonomy?.enums?.human_attention_response_outcome?.values ?? []).map(asText),
);

export function isInboxResponseOutcome(outcome) {
  return INBOX_RESPONSE_OUTCOMES.includes(asText(outcome));
}
