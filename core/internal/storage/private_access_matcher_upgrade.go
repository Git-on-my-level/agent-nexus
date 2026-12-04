package storage

import (
	"context"
	"database/sql"
	"strings"
)

// A previously prepared draft may have a reset cursor from before the
// matcher was installed, or a source cursor from before the series inputs
// were added. Upgrade the programs and rewind the source cursor together.
func upgradePrivateAccessIndependentMatcher(ctx context.Context, tx *sql.Tx) error {
	var enabled, matcher, series, guardedSeries, revision bool
	if err := tx.QueryRowContext(ctx, `SELECT enabled,
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='ra_private_match_candidates'),
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='ra_private_match_series_points_before_update'),
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='ra_private_match_series_points_delete' AND instr(sql,?)>0),
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='view' AND name='ra_private_republish_revision')
FROM ra_private_independent WHERE singleton=1`, privateAccessRetainIndependentSeriesHistory()).Scan(&enabled, &matcher, &series, &guardedSeries, &revision); err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	if _, err := tx.ExecContext(ctx, privateAccessReceiptVisibility+privateAccessArtifactHistoryTriggers()); err != nil {
		return err
	}
	if matcher && series && guardedSeries && revision {
		return nil
	}
	if !matcher {
		if err := installPrivateAccessMatcher(ctx, tx); err != nil {
			return err
		}
		if err := installPrivateAccessIndependentQueue(ctx, tx); err != nil {
			return err
		}
	} else {
		if !series || !guardedSeries {
			for _, program := range privateAccessSeriesMatcherTriggers() {
				name := strings.Fields(program)[2]
				if _, err := tx.ExecContext(ctx, "DROP TRIGGER IF EXISTS "+quoteSQLiteIdent(name)); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, program); err != nil {
					return err
				}
			}
		}
		if !revision {
			for _, program := range privateAccessRevisionParentTriggers() {
				if _, err := tx.ExecContext(ctx, program); err != nil {
					return err
				}
			}
		}
	}
	if matcher && series && revision {
		_, err := tx.ExecContext(ctx, `UPDATE ra_private_independent SET legacy_parity_epoch=NULL WHERE singleton=1`)
		return err
	}
	// Start with fresh roots and spellings, including parents renamed by the
	// previous binary. Compare remains authoritative while this scan runs.
	_, err := tx.ExecContext(ctx, `
UPDATE ra_private_independent SET stage=0,input=0,cursor1=NULL,cursor2=NULL,
revision=revision+1,scan_revision=revision+1,legacy_parity_epoch=NULL WHERE singleton=1;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,0) ON CONFLICT(singleton)
DO UPDATE SET phase=0,batches_completed=0,last_kind=NULL,last_id=NULL,last_unconditional=NULL,last_owner=NULL;
UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1;`)
	return err
}
