package primitives

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/auth"
)

type askSkipHumanKey struct{}

func WithAskSkipHuman(ctx context.Context, principal auth.Principal) context.Context {
	return context.WithValue(ctx, askSkipHumanKey{}, principal)
}

func recordAskSkipSignalTx(ctx context.Context, tx *accessTx, id string, response map[string]any, at time.Time) error {
	principal, ok := ctx.Value(askSkipHumanKey{}).(auth.Principal)
	if !ok || response["outcome"] != "skipped" {
		return nil
	}
	if err := auth.RequireHumanTx(ctx, tx, principal); err != nil {
		return err
	}
	var requester, title, topic, subject string
	err := tx.QueryRowContext(ctx, `SELECT requester,title,topic,subject_ref FROM brief_asks WHERE ask_id=? AND kind IN ('ask','approval')`, id).Scan(&requester, &title, &topic, &subject)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ask_skip_signals(ask_id,requester,title_key,topic,subject_ref,reason,skipped_at) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(ask_id) DO NOTHING`, id, requester, asklint.AskKeyNoNum(title), topic, subject,
		strings.TrimSpace(anyStringValue(response["skip_reason"])), at.UTC().Format(time.RFC3339Nano))
	return err
}

// The two reader aliases each admit at most 20 rows through the requester/time index.
const briefSkipSignalsJSON = `(SELECT json_group_array(json_object('ask_ref','event:'||ask_id,'title_key',title_key,
	'topic',topic,'subject_ref',subject_ref,'reason',reason,'skipped_at',skipped_at))
	FROM (SELECT * FROM (
		SELECT * FROM (SELECT * FROM ask_skip_signals WHERE requester=? AND skipped_at>=? ORDER BY skipped_at DESC,ask_id LIMIT 20)
		UNION ALL
		SELECT * FROM (SELECT * FROM ask_skip_signals WHERE requester=? AND skipped_at>=? ORDER BY skipped_at DESC,ask_id LIMIT 20)
	) ORDER BY skipped_at DESC,ask_id LIMIT 20))`

// Prune a bounded page during the existing ask clock maintenance.
func pruneAskPolicyFacts(ctx context.Context, tx *accessTx, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE ruling_matchers SET active=0 WHERE ruling_id IN
		(SELECT ruling_id FROM ruling_matchers WHERE active=1 AND expires_at<>'' AND expires_at<=? ORDER BY expires_at LIMIT 100)`,
		now.UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	for _, entry := range []struct {
		query string
		days  int
	}{
		{`DELETE FROM ask_skip_signals WHERE ask_id IN (SELECT ask_id FROM ask_skip_signals WHERE skipped_at<? ORDER BY skipped_at LIMIT 100)`, 30},
		{`DELETE FROM ask_lint_findings WHERE ask_id IN (SELECT ask_id FROM ask_lint_findings WHERE created_at<? ORDER BY created_at LIMIT 100)`, 180},
		{`DELETE FROM ruling_match_log WHERE (ask_id,ruling_id) IN (SELECT ask_id,ruling_id FROM ruling_match_log WHERE at<? ORDER BY at LIMIT 100)`, 30},
	} {
		if _, err := tx.ExecContext(ctx, entry.query, now.UTC().AddDate(0, 0, -entry.days).Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}
