package storage

import (
	"context"
	"database/sql"
	"time"

	"agent-nexus-core/internal/rulingid"
)

func installDecideAskColumnsAndRulingIDs(ctx context.Context, tx *sql.Tx) error {
	for _, column := range []struct {
		name, definition string
	}{
		{"topic", "TEXT NOT NULL DEFAULT ''"},
		{"answer_basis", "TEXT NOT NULL DEFAULT ''"},
		{"answer_for", "TEXT NOT NULL DEFAULT ''"},
	} {
		exists, err := sqliteTableHasColumn(ctx, tx, "brief_asks", column.name)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE brief_asks ADD COLUMN `+column.name+" "+column.definition); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_brief_asks_topic ON brief_asks(topic,state,decide_by,ask_id)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE brief_asks SET topic='group-'||substr(replace(replace(lower((SELECT batch_key FROM curation_batch_members m WHERE m.ask_id=brief_asks.ask_id)),'_','-'),':','-'),1,52)
		WHERE ask_id IN (SELECT ask_id FROM curation_batch_members)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_brief_asks_automatic_answer ON brief_asks(answer_for,answered_at DESC,ask_id) WHERE state='answered' AND answer_basis<>''`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE brief_asks SET answer_basis='default',answer_for=CASE WHEN recipient LIKE 'actor:%' THEN substr(recipient,7) ELSE recipient END WHERE state='answered' AND responder='system'
		AND (SELECT json_extract(e.payload_json,'$.payload.basis') FROM events e WHERE e.id=response_event_id)='default'`); err != nil {
		return err
	}
	return migrateRulingIDs(ctx, tx)
}

func migrateRulingIDs(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id,created_at FROM standing_rulings WHERE ruling_id IS NULL ORDER BY created_at,id`)
	if err != nil {
		return err
	}
	type legacy struct{ id, at string }
	var batch []legacy
	for rows.Next() {
		var row legacy
		if err = rows.Scan(&row.id, &row.at); err != nil {
			rows.Close()
			return err
		}
		batch = append(batch, row)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, row := range batch {
		at, err := time.Parse(time.RFC3339Nano, row.at)
		if err != nil {
			at, err = time.Parse(time.DateOnly, row.at)
			if err != nil {
				at = time.Unix(0, 0)
			}
		}
		id, err := rulingid.Next(ctx, tx, at)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE standing_rulings SET ruling_id=?,ruling_title=question,body=CASE WHEN kind='not_a_decision' THEN 'File this as a tell.' ELSE answer END,
			topic=COALESCE(NULLIF((SELECT topic FROM brief_asks WHERE ask_id=source_ask_id),''),'general'),
			source=CASE WHEN source_ask_id<>'' THEN 'event:'||source_ask_id ELSE '' END,
			status=CASE WHEN revoked_at IS NULL THEN 'active' ELSE 'revoked' END,decided_by=created_by,decided_at=created_at,
			aliases_json=json_array(id) WHERE id=?`, id, row.id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO standing_ruling_names(name,ruling_id) VALUES(?,?),(?,?)
			ON CONFLICT(name) DO UPDATE SET ruling_id=excluded.ruling_id`, row.id, id, id, id); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE standing_rulings SET title_key=lower(trim(question)) WHERE kind IN ('answer','not_a_decision')`)
	return err
}
