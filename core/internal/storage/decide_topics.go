package storage

import (
	"context"
	"database/sql"
	"time"

	"agent-nexus-core/internal/rulingid"
)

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
