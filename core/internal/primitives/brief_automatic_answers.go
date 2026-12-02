package primitives

import (
	"context"
	"encoding/json"
	"time"
)

func (b *briefBuild) decidedForYou() ([]map[string]any, bool, error) {
	out := []map[string]any{}
	if !b.reader.human() {
		return out, false, nil
	}
	id, _ := b.readerIDs()
	since := b.now.Add(-briefAnsweredWindow).Format(time.RFC3339)
	rows, err := b.s.db.QueryContext(b.groupingContext(), `WITH candidates AS (
		SELECT * FROM (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_automatic_answer
			WHERE state='answered' AND answer_basis<>'' AND answer_for=? AND answered_at>=?
			ORDER BY answered_at DESC,ask_id LIMIT ?)
		UNION
		SELECT * FROM (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_automatic_answer
			WHERE state='answered' AND answer_basis<>'' AND answer_for='' AND answered_at>=?
			ORDER BY answered_at DESC,ask_id LIMIT ?)
	)
	SELECT a.ask_id,a.title,a.answer_basis,a.answered_at,a.subject_ref,COALESCE(e.thread_id,''),a.requester,
		COALESCE(json_extract(r.payload_json,'$.payload.response_text'),'')
		FROM candidates c CROSS JOIN brief_asks a ON a.ask_id=c.ask_id
		CROSS JOIN events e ON e.id=a.ask_id CROSS JOIN events r ON r.id=a.response_event_id
		WHERE COALESCE(e.trashed_at,'')='' AND COALESCE(r.trashed_at,'')=''
		ORDER BY a.answered_at DESC,a.ask_id LIMIT ?`, id, since, BriefSectionLimit+1, since, BriefSectionLimit+1, BriefSectionLimit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var ask, title, basis, at, subject, thread, requester, text string
		if err = rows.Scan(&ask, &title, &basis, &at, &subject, &thread, &requester, &text); err != nil {
			return nil, false, err
		}
		out = append(out, map[string]any{"event_ref": "event:" + ask, "title": title, "basis": basis, "answered_at": at, "answer": text, "subject_ref": subject, "thread_id": thread, "requester_actor_id": stripActor(requester)})
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	out, truncated := trimSection(out, BriefSectionLimit)
	return out, truncated, nil
}

func (s *Store) askTopics(ctx context.Context, asks []BriefAsk) (map[string]string, error) {
	if len(asks) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(asks))
	for _, ask := range asks {
		ids = append(ids, ask.AskID)
	}
	raw, _ := json.Marshal(ids)
	rows, err := s.db.QueryContext(ctx, `SELECT ask_id,topic FROM brief_asks WHERE ask_id IN (SELECT value FROM json_each(?)) AND topic<>''`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, topic string
		if err = rows.Scan(&id, &topic); err != nil {
			return nil, err
		}
		out[id] = topic
	}
	return out, rows.Err()
}
