import { BOARD_COLUMN_KEY_VALUES } from "../../../contracts/gen/ts/dist/enums.js";

/** Lifecycle `state` on boards/topics/threads (API v0.4+). */
export const BOARD_LIFECYCLE_STATE_LABELS = {
  active: "Active",
  archived: "Archived",
  trashed: "Trashed",
};

/**
 * The board name as a list shows it: without the word the column header
 * already said.
 *
 * Boards are routinely named "Launch Readiness Board", so a BOARD column
 * reads "…Board" down every row and a card's board chip truncates on the
 * suffix ("Creative / Content Bo…"). Display only — the board keeps its
 * title, and a board actually called "Board" keeps it too.
 *
 * @param {unknown} title
 */
export function boardDisplayTitle(title) {
  const text = String(title ?? "").trim();
  const trimmed = text.replace(/\s+board$/i, "").trim();
  return trimmed || text;
}

/**
 * Board columns in contract order, titled from the key ("in_progress" reads
 * "In Progress"), so a column added to the schema renders without a second list.
 */
export const CANONICAL_BOARD_COLUMNS = BOARD_COLUMN_KEY_VALUES.map((key) => ({
  key,
  title: key.replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase()),
}));

export const CANONICAL_BOARD_COLUMN_KEYS = CANONICAL_BOARD_COLUMNS.map(
  (column) => column.key,
);
