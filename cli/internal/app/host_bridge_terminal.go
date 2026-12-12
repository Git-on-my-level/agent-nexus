package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"agent-nexus-cli/internal/integrations"
)

// A pre-release compactor removed JSON receipts after writing terminal
// shards. Even one missing shard makes a new wake indistinguishable from a
// replay. Do not run or rewrite that namespace without its original evidence.
func checkReceiptLayout(dir string) error {
	for _, name := range []string{"runtime-terminal", "terminal.lock"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return fmt.Errorf("compacted runtime receipt history detected; stop older bridges and restore original receipts before dispatch")
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	// A writer lock survives the service and is outside the receipt tree.
	// Once a writer has used this namespace, a lost tree is not a fresh one.
	if _, err := os.Lstat(filepath.Join(dir, "runtime-receipts.lock")); err == nil {
		info, err := os.Lstat(filepath.Join(dir, "runtime-receipts"))
		if err != nil || !info.IsDir() {
			return fmt.Errorf("runtime receipt directory missing or unsafe; restore original receipts before dispatch")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Uncertain addressed callbacks are fenced individually during delivery.
// Legacy runtime receipts still stop dispatch, and doctor reports uncertainty.
func checkRuntimeReceipts(dir string) error {
	_, err := inspectRuntimeReceipts(dir, false, true)
	return err
}

// Serialize only the read-check-write step. A long scan or runtime launch
// must not let a stale writer overwrite a newer outcome.
func lockRuntimeReceipt(ctx context.Context, path string, prior runtimeWakeReceipt) (func(), error) {
	dir := filepath.Dir(filepath.Dir(path))
	if err := checkReceiptLayout(dir); err != nil {
		return nil, err
	}
	unlock, err := integrations.Lock(ctx, filepath.Join(dir, "runtime-receipts.lock"))
	if err != nil {
		return nil, err
	}
	current, err := readRuntimeReceipt(path)
	if os.IsNotExist(err) && prior.State == "" || err == nil && current == prior {
		return unlock, nil
	}
	unlock()
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("runtime receipt changed concurrently")
}

func readRuntimeReceipt(path string) (runtimeWakeReceipt, error) {
	var r runtimeWakeReceipt
	raw, err := integrations.PrivateRead(path)
	if err != nil {
		return r, err
	}
	if err = json.Unmarshal(raw, &r); err != nil {
		return r, err
	}
	switch r.State {
	case "prepared", "delivered", "failed", "acknowledged", "executing", "uncertain":
		return r, nil
	default:
		return r, fmt.Errorf("unrecognized runtime receipt state")
	}
}

// The receipts themselves are authoritative, including after crashes and
// writes by older bridges. Bound directory memory without truncating history.
func walkRuntimeReceipts(namespace string, visit func(string, runtimeWakeReceipt) error) error {
	if err := checkReceiptLayout(namespace); err != nil {
		return err
	}
	dir := filepath.Join(namespace, "runtime-receipts")
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("unsafe runtime receipt directory")
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	for {
		names, err := d.Readdirnames(256)
		for _, name := range names {
			if !strings.HasSuffix(name, ".json") {
				continue
			}
			path := filepath.Join(dir, name)
			r, e := readRuntimeReceipt(path)
			if e != nil {
				return e
			}
			if e = visit(path, r); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func inspectRuntimeReceipts(dir string, live, dispatch bool) (bool, error) {
	return inspectRuntimeReceiptsContext(context.Background(), dir, live, dispatch, "", runtimeWakeReceipt{})
}
func inspectRuntimeReceiptsContext(ctx context.Context, dir string, live, dispatch bool, ownPath string, prior runtimeWakeReceipt) (bool, error) {
	inProgress := false
	err := walkRuntimeReceipts(dir, func(path string, r runtimeWakeReceipt) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.State != "executing" && r.State != "uncertain" {
			return nil
		}
		// Another wake can be reconciled while our child is running. Only
		// this exact in-flight publication can finish across that rescan.
		if path == ownPath && r.State == "executing" && r == prior {
			return nil
		}
		if dispatch && strings.HasPrefix(r.Wake, "handoff-") {
			return nil
		}
		if live && r.State == "executing" {
			inProgress = true
			return nil
		}
		return fmt.Errorf("runtime outcome uncertain; reconcile retained runtime receipt")
	})
	return inProgress && err == nil, err
}

// Only the dispatcher holding every consumer.lock can produce new run
// attempts. Reconcile can settle existing attempts. Directory timestamps
// detect unexpected atomic publications, never establish admission on their
// own. A different fence must start with a new, empty map.
type runtimeAdmission map[string]receiptStamp
type receiptStamp struct{ lock, receipts os.FileInfo }

func (a runtimeAdmission) check(ctx context.Context, dir string) error {
	return a.checkBeforeWrite(ctx, dir, "", runtimeWakeReceipt{})
}

func (a runtimeAdmission) checkBeforeWrite(ctx context.Context, dir, ownPath string, prior runtimeWakeReceipt) error {
	if a == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := checkReceiptLayout(dir); err != nil {
		return err
	}
	lock, err := os.Lstat(filepath.Join(dir, "consumer.lock"))
	if err != nil {
		return err
	}
	if !lock.Mode().IsRegular() {
		return fmt.Errorf("unsafe consumer lock")
	}
	root := filepath.Join(dir, "runtime-receipts")
	prev, ok := a[dir]
	if !ok {
		if err := os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
			return err
		}
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || ok && (!os.SameFile(prev.lock, lock) || !os.SameFile(prev.receipts, info)) {
		return fmt.Errorf("runtime receipt namespace changed")
	}
	if ok && info.ModTime().Equal(prev.receipts.ModTime()) {
		return nil
	}
	if _, err = inspectRuntimeReceiptsContext(ctx, dir, false, true, ownPath, prior); err != nil {
		return err
	}
	after, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !os.SameFile(info, after) || !after.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("runtime receipts changed during inspection")
	}
	a[dir] = receiptStamp{lock, info}
	return nil
}

// Advance the snapshot only for our own successful atomic publications,
// never by sampling the directory after a potentially long callback.
func (a runtimeAdmission) recordWrite(dir string) error {
	if a == nil {
		return nil
	}
	prev := a[dir]
	info, err := os.Lstat(filepath.Join(dir, "runtime-receipts"))
	if err != nil {
		return err
	}
	if !os.SameFile(prev.receipts, info) {
		return fmt.Errorf("runtime receipt namespace changed")
	}
	prev.receipts = info
	a[dir] = prev
	return nil
}
