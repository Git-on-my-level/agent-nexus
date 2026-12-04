package storage

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func init() {
	useFreshWorkspaceTemplate = true
	prepareFreshWorkspaceTemplate = prepareFreshTemplateOnce
}

var (
	freshTemplateOnce  sync.Once
	freshTemplateErr   error
	freshTemplateOwner atomic.Int64
)

func prepareFreshTemplateOnce() error {
	return enterFreshTemplate(&freshTemplateOwner, &freshTemplateOnce, &freshTemplateErr, buildFreshWorkspaceTemplate)
}

// enterFreshTemplate runs build once. The builder's own re-entrant publish
// returns immediately so it can migrate for real and capture the bytes.
// Every other goroutine waits on once; a process-wide counter would let them
// pass the barrier and read the template while it is published.
func enterFreshTemplate(owner *atomic.Int64, once *sync.Once, stored *error, build func() error) error {
	if id := currentGoroutineID(); id != 0 && id == owner.Load() {
		return nil
	}
	once.Do(func() {
		owner.Store(currentGoroutineID())
		*stored = build()
		owner.Store(0)
	})
	return *stored
}

func currentGoroutineID() int64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	const prefix = "goroutine "
	if n < len(prefix) {
		return 0
	}
	var id int64
	for i := len(prefix); i < n; i++ {
		c := buf[i]
		if c < '0' || c > '9' {
			break
		}
		id = id*10 + int64(c-'0')
	}
	return id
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

func TestFreshTemplateGateWaitsForTheBuilder(t *testing.T) {
	var owner atomic.Int64
	var once sync.Once
	var stored error
	var template []byte
	entered := make(chan struct{})
	release := make(chan struct{})
	builderDone := make(chan error, 1)
	go func() {
		builderDone <- enterFreshTemplate(&owner, &once, &stored, func() error {
			close(entered)
			<-release
			template = []byte("checkpoint")
			return nil
		})
	}()
	<-entered
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := enterFreshTemplate(&owner, &once, &stored, func() error {
				t.Errorf("waiter rebuilt the template")
				return nil
			}); err != nil {
				t.Errorf("waiter: %v", err)
			}
			if string(template) != "checkpoint" {
				t.Errorf("waiter saw %q", template)
			}
		}()
	}
	close(release)
	wg.Wait()
	if err := <-builderDone; err != nil {
		t.Fatal(err)
	}
}

func TestParallelFreshWorkspaceOpensMatchTheRegistry(t *testing.T) {
	const n = 8
	roots := make([]string, n)
	for i := range roots {
		roots[i] = t.TempDir()
	}
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for _, root := range roots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ws, err := InitializeWorkspace(context.Background(), root)
			if err != nil {
				errs <- err
				return
			}
			defer ws.Close()
			var recorded int
			if err = ws.DB().QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&recorded); err != nil {
				errs <- err
				return
			}
			if recorded != len(migrations) {
				errs <- fmt.Errorf("recorded %d migrations, registry has %d", recorded, len(migrations))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
