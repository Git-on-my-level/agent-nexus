import { coreClient } from "./coreClient.js";
import { filterTopLevelDocuments } from "./documentVisibility.js";

export async function searchDocuments(query, limit = 20) {
  const response = await coreClient.listDocuments({
    q: query,
    limit,
  });
  return filterTopLevelDocuments(response.documents);
}

export async function searchWork(query, limit = 20) {
  const response = await coreClient.listWork({
    q: query,
    limit,
    // Results show the computed status, which core sends only when asked.
    summary: 1,
  });
  return Array.isArray(response.work) ? response.work : [];
}

/**
 * boards.list returns rows shaped as `{ board, summary }` where `summary` is list
 * projection / stats (not `board.summary`). Callers that need a flat board record
 * (search palette, pickers) must read the inner `board` map.
 */
export function boardRecordFromBoardsListRow(row) {
  if (!row || typeof row !== "object") {
    return row;
  }
  if (row.board && typeof row.board === "object") {
    return row.board;
  }
  return row;
}
