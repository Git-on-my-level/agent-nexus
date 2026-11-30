package primitives

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestAskSubjectBoardPrivateDefaultAndReplacement(t *testing.T) {
	t.Parallel()
	s, ws, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	board, err := s.GetBoard(ctx, anyStringValue(card["board_id"]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchThread(ctx, "requester", anyStringValue(board["thread_id"]), map[string]any{"pm_actor_id": "requester"}, nil); err != nil {
		t.Fatal(err)
	}
	topic, err := s.CreateTopic(ctx, "writer", map[string]any{"title": "Accessible topic", "summary": "Public topic"})
	if err != nil {
		t.Fatal(err)
	}
	scope := WithAccessScope(ctx, AccessScope{ActorID: "writer"})
	if _, err = s.GetBoard(scope, defaultWorkBoardID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("default board should be hidden: %v", err)
	}
	publish := func() string {
		t.Helper()
		ask, err := s.AppendTaskAttentionEvent(scope, "writer", map[string]any{"type": "human_attention_requested", "thread_id": topic.Topic["thread_id"], "refs": []string{anyStringValue(topic.Topic["ref"])}, "payload": map[string]any{"subject_ref": topic.Topic["ref"], "title": "Legacy topic question", "requester_actor_id": "writer", "again": true, "response_proposals": []string{"Proceed", "Wait"}}})
		if err != nil {
			t.Fatal(err)
		}
		work, err := s.GetWork(scope, anyStringValue(asMapValue(ask["payload"])["subject_ref"]))
		if err != nil {
			t.Fatal(err)
		}
		var boardID string
		if err = ws.DB().QueryRow(`SELECT board_id FROM cards WHERE id=?`, work["id"]).Scan(&boardID); err != nil {
			t.Fatal(err)
		}
		if boardID == defaultWorkBoardID {
			t.Fatal("used hidden reserved board")
		}
		return boardID
	}
	first := publish()
	if again := publish(); again != first {
		t.Fatal("did not reuse subject board")
	}
	if _, err = s.PatchThread(ctx, "requester", first, map[string]any{"pm_actor_id": "requester"}, nil); err != nil {
		t.Fatal(err)
	}
	second := publish()
	if second == first {
		t.Fatal("reused newly hidden board")
	}
	if _, err = s.ArchiveBoard(scope, "writer", second); err != nil {
		t.Fatal(err)
	}
	third := publish()
	if third == second || publish() != third {
		t.Fatal("did not replace archived board and reuse replacement")
	}
}

func TestAskSubjectBoardAllocationRollsBackAndSerializes(t *testing.T) {
	t.Parallel()
	s, ws, _, _ := askDeliveryFixture(t)
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	board, err := standingAskBoardTx(ctx, tx, "rollback-writer")
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"boards", "threads"} {
		var count int
		if err = ws.DB().QueryRow(`SELECT count(*) FROM `+table+` WHERE id=?`, board.ID).Scan(&count); err != nil || count != 0 {
			t.Fatalf("orphan %s: %d %v", table, count, err)
		}
	}
	var count int
	if err = ws.DB().QueryRow(`SELECT count(*) FROM ask_subject_boards`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orphan pointer: %d %v", count, err)
	}
	var wg sync.WaitGroup
	ids := make(chan string, 4)
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				errs <- err
				return
			}
			defer tx.Rollback()
			board, err := standingAskBoardTx(ctx, tx, "concurrent-writer")
			if err == nil {
				err = tx.Commit()
			}
			if err != nil {
				errs <- err
				return
			}
			ids <- board.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	first := ""
	for id := range ids {
		if first != "" && id != first {
			t.Fatal("concurrent allocation created extra boards")
		}
		first = id
	}
}

func TestAskStandingCardAndLegacyRead(t *testing.T) {
	s, ws, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	detail := strings.Repeat("Context and consequences. ", 30)
	event := map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "summary": detail, "refs": []string{"thread:" + anyStringValue(card["thread_id"])}, "payload": map[string]any{"subject_ref": "thread:" + anyStringValue(card["thread_id"]), "title": "Accept the change?", "body": detail, "requester_actor_id": "requester", "response_proposals": []string{"Proceed", "Wait"}}}
	ask, err := s.AppendTaskAttentionEvent(ctx, "requester", event)
	if err != nil {
		t.Fatal(err)
	}
	work, err := s.GetWork(ctx, anyStringValue(asMapValue(ask["payload"])["subject_ref"]))
	if err != nil || work["title"] != "Asks" {
		t.Fatalf("card title: %#v %v", work, err)
	}
	var revisionID string
	if err = ws.DB().QueryRow(`SELECT head_revision_id FROM cards WHERE id=?`, work["id"]).Scan(&revisionID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.GetArtifactContent(ctx, revisionID); err != nil {
		t.Fatalf("compatibility card blob: %v", err)
	}
	// Historical import remains permissive; new-write HTTP validation never rewrites it.
	event["payload"].(map[string]any)["title"] = detail
	legacy, err := s.AppendEvent(ctx, "requester", event)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.GetEvent(ctx, anyStringValue(legacy["id"]))
	if err != nil || asMapValue(saved["payload"])["title"] != detail {
		t.Fatalf("legacy title: %#v %v", saved, err)
	}
}

func TestAskBatchStandingCardBlobSurvivesCommit(t *testing.T) {
	s, ws, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	threadRef := "thread:" + anyStringValue(card["thread_id"])
	member := func(title string) map[string]any {
		return map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{threadRef}, "payload": map[string]any{"subject_ref": threadRef, "title": title, "requester_actor_id": "requester"}}
	}
	response, _, err := s.AppendTaskAttentionEventBatch(ctx, "requester", "", "", []map[string]any{member("Batch card A?"), member("Batch card B?")})
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := response["events"].([]map[string]any)
	for _, event := range stored {
		work, err := s.GetWork(ctx, anyStringValue(asMapValue(event["payload"])["subject_ref"]))
		if err != nil {
			t.Fatal(err)
		}
		var revisionID string
		if err = ws.DB().QueryRow(`SELECT head_revision_id FROM cards WHERE id=?`, work["id"]).Scan(&revisionID); err != nil {
			t.Fatal(err)
		}
		if _, _, err = s.GetArtifactContent(ctx, revisionID); err != nil {
			t.Fatalf("batch compatibility card blob: %v", err)
		}
	}
}
