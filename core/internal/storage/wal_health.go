package storage

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"agent-nexus-core/internal/requesttiming"
	"github.com/google/uuid"
)

// WALHealth is the latest passive checkpoint observation. Negative counters
// mean no observation (startup or an unsuccessful checkpoint).
type WALHealth struct {
	Schema                    int        `json:"schema"`
	BootID                    string     `json:"boot_id"`
	ObservedAt                time.Time  `json:"observed_at"`
	IntervalSeconds           int64      `json:"interval_seconds"`
	WALBytes                  int64      `json:"wal_bytes"`
	LogFrames                 int64      `json:"log_frames"`
	CheckpointedFrames        int64      `json:"checkpointed_frames"`
	Busy                      int64      `json:"busy"`
	Pinned                    bool       `json:"pinned"`
	PinnedConsecutive         int        `json:"pinned_consecutive"`
	PinnedSince               *time.Time `json:"pinned_since"`
	OldestReadSnapshotSeconds int64      `json:"oldest_read_snapshot_seconds"`
	OldestReadSnapshotOp      string     `json:"oldest_read_snapshot_op"`
}

func unknownCheckpoint() walCheckpointResult {
	return walCheckpointResult{busy: -1, logFrames: -1, checkpointedFrames: -1}
}

// On Linux the host can independently identify the container entrypoint by
// its PID namespace and process start ticks. A UUID identifies other runtimes.
func processBootID() string {
	ns, err := os.Readlink("/proc/self/ns/pid")
	raw, readErr := os.ReadFile("/proc/self/stat")
	if err == nil && readErr == nil {
		text := string(raw)
		if i := strings.LastIndexByte(text, ')'); i >= 0 {
			fields := strings.Fields(text[i+1:])
			if len(fields) > 19 {
				if _, err := strconv.ParseUint(fields[19], 10, 64); err == nil {
					return ns + "@" + fields[19]
				}
			}
		}
	}
	return uuid.NewString()
}

type walPublisher struct {
	dir, bootID string
	interval    time.Duration
	now         func() time.Time
	latest      atomic.Pointer[WALHealth]
	writeFailed bool // single watchdog publisher
	mu          sync.Mutex
	readers     map[*trackedRead]struct{}
}

func newWALPublisher(dir string, interval time.Duration) *walPublisher {
	return &walPublisher{dir: dir, bootID: processBootID(), interval: interval, now: time.Now, readers: make(map[*trackedRead]struct{})}
}

func (w *Workspace) WALHealth(context.Context) *WALHealth {
	if w == nil || w.processLock == nil || w.processLock.health == nil {
		return nil
	}
	return w.processLock.health.latest.Load()
}

type trackedRead struct {
	driver.Tx
	owner *walPublisher
	start time.Time
	op    string
}

func (p *walPublisher) track(ctx context.Context, tx driver.Tx) driver.Tx {
	op := requesttiming.Op(ctx)
	if op == "unattributed" {
		if loop, ok := pprof.Label(ctx, "loop"); ok {
			op = loop
		}
	}
	t := &trackedRead{tx, p, p.now(), op}
	p.mu.Lock()
	p.readers[t] = struct{}{}
	p.mu.Unlock()
	return t
}
func (t *trackedRead) release() {
	t.owner.mu.Lock()
	delete(t.owner.readers, t)
	t.owner.mu.Unlock()
}
func (t *trackedRead) Commit() error   { defer t.release(); return t.Tx.Commit() }
func (t *trackedRead) Rollback() error { defer t.release(); return t.Tx.Rollback() }

func (p *walPublisher) publish(size int64, cp walCheckpointResult, consecutive int) {
	now := p.now().UTC()
	h := &WALHealth{
		Schema: 1, BootID: p.bootID, ObservedAt: now,
		IntervalSeconds: int64(p.interval.Round(time.Second) / time.Second),
		WALBytes:        size, LogFrames: cp.logFrames, CheckpointedFrames: cp.checkpointedFrames,
		Busy: cp.busy, Pinned: consecutive > 0, PinnedConsecutive: consecutive,
	}
	if p.interval > 0 && h.IntervalSeconds == 0 {
		h.IntervalSeconds = 1
	}

	if h.Pinned {
		h.PinnedSince = &h.ObservedAt
		if old := p.latest.Load(); old != nil && old.PinnedSince != nil {
			h.PinnedSince = old.PinnedSince
		}
	}
	p.mu.Lock()
	var oldest *trackedRead
	for r := range p.readers {
		if oldest == nil || r.start.Before(oldest.start) {
			oldest = r
		}
	}
	p.mu.Unlock()
	if oldest != nil {
		h.OldestReadSnapshotOp = oldest.op
		h.OldestReadSnapshotSeconds = int64(now.Sub(oldest.start) / time.Second)
	}
	p.latest.Store(h)
	err := writeWALHealth(p.dir, h)
	if err != nil && !p.writeFailed {
		log.Printf("WAL health publication failed: %v", err)
	}
	p.writeFailed = err != nil
}

func writeWALHealth(dir string, h *WALHealth) error {
	f, err := os.CreateTemp(dir, ".wal-health-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(h)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "wal-health.json"))
}
