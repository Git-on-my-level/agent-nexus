package storage

import "context"

// RetirePrivateAccessLegacyForTest runs the journal-177 fence and the full
// drain on an open, settled workspace without the recovery-pin and bundle
// gate, which storage tests cover. Tests in other packages use it to run
// consumers against an actually dropped ledger; it is not a serving path.
func RetirePrivateAccessLegacyForTest(ctx context.Context, w *Workspace) (PrivateAccessDropResult, error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return PrivateAccessDropResult{}, err
	}
	defer tx.Rollback()
	status, err := readPrivateAccessRetirementPrerequisites(ctx, tx, w.layout.RootDir, true)
	if err != nil {
		return PrivateAccessDropResult{}, err
	}
	if status.Phase == "" {
		if !status.Settled || status.ParityMissing != 0 || status.ParityExtra != 0 {
			return PrivateAccessDropResult{}, errPrivateAccessFixtureUnsettled
		}
		if _, err := startPrivateAccessDropTx(ctx, tx, PrivateAccessBackup{ID: "test-fixture"}, 0); err != nil {
			return PrivateAccessDropResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PrivateAccessDropResult{}, err
		}
	} else {
		tx.Rollback()
	}
	return continuePrivateAccessRetirement(ctx, w.db, w.layout.DatabasePath, defaultPrivateAccessDrain)
}

type privateAccessFixtureError string

func (e privateAccessFixtureError) Error() string { return string(e) }

const errPrivateAccessFixtureUnsettled = privateAccessFixtureError("retirement fixture needs a settled independent workspace with live parity")
