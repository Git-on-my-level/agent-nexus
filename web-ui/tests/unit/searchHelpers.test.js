import { describe, expect, it, vi, beforeEach } from "vitest";

import {
  searchDocuments,
  boardRecordFromBoardsListRow,
} from "../../src/lib/searchHelpers.js";

vi.mock("../../src/lib/coreClient.js", () => ({
  coreClient: {
    listDocuments: vi.fn(),
  },
}));

import { coreClient } from "../../src/lib/coreClient.js";

describe("searchHelpers", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe("searchDocuments", () => {
    it("calls coreClient.listDocuments with query and limit", async () => {
      const mockDocs = [
        { id: "doc-1", title: "Test Document" },
        {
          id: "agentreg.hermes",
          title: "Agent registration @hermes",
          labels: ["agent-registration"],
        },
        { id: "doc-2", title: "Another Document" },
      ];
      coreClient.listDocuments.mockResolvedValue({ documents: mockDocs });

      const result = await searchDocuments("test", 15);

      expect(coreClient.listDocuments).toHaveBeenCalledWith({
        q: "test",
        limit: 15,
      });
      expect(result).toEqual([
        { id: "doc-1", title: "Test Document" },
        { id: "doc-2", title: "Another Document" },
      ]);
    });

    it("uses default limit of 20 when not specified", async () => {
      coreClient.listDocuments.mockResolvedValue({ documents: [] });

      await searchDocuments("query");

      expect(coreClient.listDocuments).toHaveBeenCalledWith({
        q: "query",
        limit: 20,
      });
    });

    it("returns empty array when response has no documents", async () => {
      coreClient.listDocuments.mockResolvedValue({});

      const result = await searchDocuments("test");

      expect(result).toEqual([]);
    });
  });

  describe("boardRecordFromBoardsListRow", () => {
    it("returns inner board when present", () => {
      const board = { id: "b1", title: "T" };
      expect(boardRecordFromBoardsListRow({ board, summary: {} })).toEqual(
        board,
      );
    });

    it("returns row when already flat (tests / legacy)", () => {
      const row = { id: "b1", title: "T" };
      expect(boardRecordFromBoardsListRow(row)).toEqual(row);
    });
  });
});
