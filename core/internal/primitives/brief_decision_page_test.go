package primitives

import (
	"context"
	"testing"
)

// Permalink and page reads must seek an ask index and the threads primary
// key. Pages use the existing recipient+state index. A sort of that reader's
// open asks is the same bound as the count, not a workspace scan.
func TestBriefDecisionReadsSeekRecipientAndInboxIndexes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	workspace, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	const pred = `COALESCE(json_extract(brief_ask_thread.body_json,'$.pm_actor_id'),'') IN ('', ?)`
	scope := WithAccessScope(ctx, AccessScope{ActorID: "reader"})
	sibling := `a.batch_id=? AND a.batch_id<>'' AND a.state='open' AND (a.recipient IN (?,?) OR a.recipient='') AND a.requester NOT IN (?,?) ORDER BY a.created_at,a.ask_id LIMIT ?`
	for _, tc := range []struct {
		name, query string
		args        []any
		index       string
		multi       bool
	}{
		{"page", briefIndexedAskSQL("", pred, decisionPageWhere(false)), []any{"reader", "reader", "reader", "actor:reader", 51}, "idx_attention_asks_recipient", true},
		{"page-cursor", briefIndexedAskSQL("", pred, decisionPageWhere(true)), []any{"reader", "reader", "reader", "actor:reader", "ask-1", 51}, "idx_attention_asks_recipient", true},
		{"count", briefDecisionCountSQL(pred), []any{"", "reader", "actor:reader", "reader"}, "idx_attention_asks_recipient", false},
		{"inbox", briefIndexedAskSQL(idxBriefAsksInboxItem, pred, `a.inbox_item_id=? LIMIT 2`), []any{"reader", "inbox:ask:1"}, idxBriefAsksInboxItem, true},
		{"ask", briefIndexedAskSQL("", pred, `a.ask_id=? LIMIT 2`), []any{"reader", "ask-1"}, "sqlite_autoindex_brief_asks_1", true},
		{"batch", briefIndexedAskSQL(idxBriefAsksBatch, pred, sibling), []any{"reader", "batch-1", "reader", "actor:reader", "reader", "actor:reader", 10}, idxBriefAsksBatch, true},
	} {
		raw := explainQueryPlan(t, workspace.DB(), tc.query, tc.args...)
		assertAskPlan(t, tc.name+" raw", raw, tc.index, tc.multi)
		scoped := explainQueryPlan(t, workspace.DB(), scopeRead(scope, tc.query), tc.args...)
		assertAskPlan(t, tc.name+" scoped", scoped, tc.index, tc.multi)
	}
}
