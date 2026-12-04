package storage

import (
	"context"
	"fmt"
	"os"
	"sync"
)

func init() {
	useFreshWorkspaceTemplate = true
	prepareFreshWorkspaceTemplate = prepareFreshTemplateOnce
}

var (
	freshTemplateOnce  sync.Once
	freshTemplateErr   error
	freshTemplateBuild int
)

func prepareFreshTemplateOnce() error {
	// buildFreshWorkspaceTemplate opens a workspace, which publishes again.
	// That nested publish must migrate for real; the bytes are captured after
	// it closes.
	if freshTemplateBuild > 0 {
		return nil
	}
	freshTemplateOnce.Do(func() {
		freshTemplateBuild++
		freshTemplateErr = buildFreshWorkspaceTemplate()
		freshTemplateBuild--
	})
	return freshTemplateErr
}

func buildFreshWorkspaceTemplate() error {
	dir, err := os.MkdirTemp("", "anx-fresh-template-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	ws, err := InitializeWorkspace(context.Background(), dir)
	if err != nil {
		return err
	}
	var recorded int
	if err = ws.DB().QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&recorded); err != nil {
		_ = ws.Close()
		return err
	}
	if recorded != len(migrations) {
		_ = ws.Close()
		return fmt.Errorf("template recorded %d migrations, registry has %d", recorded, len(migrations))
	}
	var busy, logPages, checkpointed int
	if err = ws.DB().QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logPages, &checkpointed); err != nil {
		_ = ws.Close()
		return err
	}
	if busy != 0 {
		_ = ws.Close()
		return fmt.Errorf("template checkpoint busy")
	}
	if err = ws.Close(); err != nil {
		return err
	}
	path := ws.Layout().DatabasePath
	if info, statErr := os.Stat(path + "-wal"); statErr == nil && info.Size() > 0 {
		return fmt.Errorf("template WAL not checkpointed (%d bytes)", info.Size())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("empty workspace template")
	}
	freshTemplate = data
	return nil
}
