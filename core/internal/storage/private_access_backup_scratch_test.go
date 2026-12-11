package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func TestPrivateAccessBackupScratchSpacePreflight(t *testing.T) {
	path, payload := privateAccessCompressedFixture(t)
	for _, tc := range []struct {
		name      string
		freeBytes []int64
		spaceErr  error
		wantError string
	}{
		{name: "unmeasurable", freeBytes: []int64{0}, spaceErr: errors.New("cannot stat volume"), wantError: "measure free space"},
		{name: "margin", freeBytes: []int64{privateAccessBackupMargin}, wantError: "insufficient scratch space"},
		{name: "decoded payload", freeBytes: []int64{privateAccessBackupMargin + int64(len(payload)) - 1}, wantError: "insufficient scratch space"},
		{name: "changed availability", freeBytes: []int64{privateAccessBackupMargin + int64(len(payload)), privateAccessBackupMargin}, wantError: "insufficient scratch space"},
		{name: "fits", freeBytes: []int64{privateAccessBackupMargin + int64(len(payload)), privateAccessBackupMargin + int64(len(payload))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			checks := 0
			raw, cleanup, err := inflatePrivateAccessBackup(context.Background(), path, dir, func(scratch string) (int64, error) {
				_, statErr := os.Stat(filepath.Join(scratch, privateAccessBackupTempDB))
				if !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("verifier opened its output before checking capacity: %v", statErr)
				}
				free := tc.freeBytes[checks]
				checks++
				return free, tc.spaceErr
			})
			if cleanup != nil {
				defer cleanup()
			}
			if checks != len(tc.freeBytes) {
				t.Fatalf("checked available bytes %d times, expected %d", checks, len(tc.freeBytes))
			}
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("verification error = %v, want %q", err, tc.wantError)
				}
				return
			}
			scopeMust(t, err)
			canonicalDir, err := filepath.EvalSymlinks(dir)
			scopeMust(t, err)
			if !strings.HasPrefix(raw, canonicalDir+string(filepath.Separator)) {
				t.Fatalf("decompressed outside the configured volume: %s", raw)
			}
			name, err := privateAccessBackupScratchName()
			scopeMust(t, err)
			if filepath.Dir(raw) != filepath.Join(canonicalDir, name) {
				t.Fatalf("decoded database %s is not in the private scratch directory", raw)
			}
			got, err := os.ReadFile(raw)
			scopeMust(t, err)
			if !bytes.Equal(got, payload) {
				t.Fatal("decoded payload changed")
			}
		})
	}
}

func TestPrivateAccessBackupScratchDoesNotUseUnprivateDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits")
	}
	path, payload := privateAccessCompressedFixture(t)
	name, err := privateAccessBackupScratchName()
	scopeMust(t, err)
	if name == "anx-backup-verification--1" || strings.ContainsAny(name, `/\`) {
		t.Fatalf("scratch name %q is shared across accounts", name)
	}
	inflate := func(t *testing.T, base string) string {
		t.Helper()
		raw, cleanup, err := inflatePrivateAccessBackup(context.Background(), path, base, func(string) (int64, error) {
			return privateAccessBackupMargin + int64(len(payload)), nil
		})
		t.Cleanup(func() {
			if cleanup != nil {
				cleanup()
			}
		})
		scopeMust(t, err)
		got, err := os.ReadFile(raw)
		scopeMust(t, err)
		if !bytes.Equal(got, payload) {
			t.Fatal("decoded payload changed")
		}
		if err := securePrivateAccessBackupScratch(filepath.Dir(raw)); err != nil {
			t.Fatalf("decoded database directory is not private: %v", err)
		}
		info, err := os.Lstat(raw)
		scopeMust(t, err)
		if info.Mode().Perm() != 0600 {
			t.Fatalf("decoded database mode = %o", info.Mode().Perm())
		}
		return raw
	}
	t.Run("group readable", func(t *testing.T) {
		base, err := filepath.EvalSymlinks(t.TempDir())
		scopeMust(t, err)
		poisoned := filepath.Join(base, name)
		scopeMust(t, os.Mkdir(poisoned, 0755))
		marker := filepath.Join(poisoned, "marker")
		scopeMust(t, os.WriteFile(marker, []byte("keep"), 0644))
		raw := inflate(t, base)
		if filepath.Dir(raw) == poisoned {
			t.Fatal("decoded database written into a non-private scratch directory")
		}
		if _, err := os.Stat(filepath.Join(poisoned, privateAccessBackupTempDB)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("non-private scratch received a database: %v", err)
		}
		got, err := os.ReadFile(marker)
		scopeMust(t, err)
		if string(got) != "keep" {
			t.Fatalf("poisoned scratch marker = %q", got)
		}
	})
	t.Run("symlink", func(t *testing.T) {
		base, err := filepath.EvalSymlinks(t.TempDir())
		scopeMust(t, err)
		outside := filepath.Join(base, "outside")
		scopeMust(t, os.Mkdir(outside, 0700))
		scopeMust(t, os.Symlink(outside, filepath.Join(base, name)))
		raw := inflate(t, base)
		if filepath.Dir(raw) == outside {
			t.Fatal("decoded database written through a scratch symlink")
		}
		if _, err := os.Stat(filepath.Join(outside, privateAccessBackupTempDB)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("symlink target received a database: %v", err)
		}
	})
	t.Run("planted file", func(t *testing.T) {
		base, err := filepath.EvalSymlinks(t.TempDir())
		scopeMust(t, err)
		planted := filepath.Join(base, name)
		scopeMust(t, os.WriteFile(planted, []byte("planted"), 0644))
		raw := inflate(t, base)
		if raw == planted {
			t.Fatal("decoded database replaced a planted scratch path")
		}
		got, err := os.ReadFile(planted)
		scopeMust(t, err)
		if string(got) != "planted" {
			t.Fatalf("planted file = %q", got)
		}
	})
}

func TestPrivateAccessBackupScratchSignalCleanup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX signals")
	}
	path, _ := privateAccessCompressedFixture(t)
	for _, sig := range []os.Signal{syscall.SIGTERM, os.Kill} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv(privateAccessBackupTempEnv, dir)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPrivateAccessBackupScratchSignalHelper$")
			cmd.Env = append(os.Environ(), "ANX_TEST_BACKUP_SCRATCH_SOURCE="+path)
			stdout, err := cmd.StdoutPipe()
			scopeMust(t, err)
			cmd.Stderr = os.Stderr
			scopeMust(t, cmd.Start())
			defer func() {
				cancel()
				if cmd.ProcessState == nil {
					_ = cmd.Wait()
				}
			}()
			// The helper reports readiness while it holds the lock and the
			// decoded payload, just as during SQLite integrity verification.
			var raw string
			_, err = fmt.Fscanln(stdout, &raw)
			scopeMust(t, err)
			_, err = os.Stat(raw)
			scopeMust(t, err)
			scopeMust(t, cmd.Process.Signal(sig))
			_, err = io.Copy(io.Discard, stdout)
			scopeMust(t, err)
			waitErr := cmd.Wait()
			if sig == os.Kill {
				if waitErr == nil {
					t.Fatal("SIGKILL helper exited successfully")
				}
				// A hard kill bypasses defers. A new verifier must reclaim
				// the orphan before measuring the volume's free space.
				_, _, err := inflatePrivateAccessBackup(ctx, path, dir, func(string) (int64, error) {
					_, statErr := os.Stat(raw)
					if !errors.Is(statErr, os.ErrNotExist) {
						t.Fatalf("space check ran before orphan cleanup: %v", statErr)
					}
					return 0, nil
				})
				if err == nil || !strings.Contains(err.Error(), "insufficient scratch space") {
					t.Fatalf("orphan cleanup did not reach capacity check: %v", err)
				}
			} else {
				scopeMust(t, waitErr)
			}
			if _, err := os.Stat(raw); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("verification scratch file remains: %v", err)
			}
		})
	}
}

func TestPrivateAccessBackupScratchSignalHelper(t *testing.T) {
	path := os.Getenv("ANX_TEST_BACKUP_SCRATCH_SOURCE")
	if path == "" {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	raw, cleanup, err := inflatePrivateAccessBackup(ctx, path, os.Getenv(privateAccessBackupTempEnv), func(string) (int64, error) {
		return privateAccessBackupMargin + 1<<20, nil
	})
	scopeMust(t, err)
	defer cleanup()
	fmt.Println(raw)
	<-ctx.Done()
}

func privateAccessCompressedFixture(t *testing.T) (string, []byte) {
	t.Helper()
	// Backup verification refuses symlinked paths; macOS temp dirs are links.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	scopeMust(t, err)
	path := filepath.Join(dir, "fixture.sqlite.zst")
	file, err := os.Create(path)
	scopeMust(t, err)
	payload := bytes.Repeat([]byte("compressible SQLite fixture pages\n"), 128)
	writer, err := zstd.NewWriter(file)
	scopeMust(t, err)
	_, err = writer.Write(payload)
	scopeMust(t, err)
	scopeMust(t, writer.Close())
	scopeMust(t, file.Close())
	return path, payload
}

func TestPrivateAccessBackupStreamCompareWritesNothing(t *testing.T) {
	path, payload := privateAccessCompressedFixture(t)
	compressed, err := os.ReadFile(path)
	scopeMust(t, err)
	compressedSum := fmt.Sprintf("%x", sha256.Sum256(compressed))
	decodedSum := fmt.Sprintf("%x", sha256.Sum256(payload))
	flipped := bytes.Clone(payload)
	flipped[len(flipped)-1] ^= 1
	for _, tc := range []struct {
		name    string
		live    []byte
		decoded string
		same    bool
		wantErr string
	}{
		{name: "identical", live: payload, decoded: decodedSum, same: true},
		{name: "one byte differs", live: flipped, decoded: decodedSum},
		{name: "live shorter", live: payload[:len(payload)-1], decoded: decodedSum},
		{name: "live longer", live: append(bytes.Clone(payload), 0), decoded: decodedSum},
		{name: "manifest digest", live: payload, decoded: strings.Repeat("0", 64), wantErr: "payload checksum mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			live := filepath.Join(dir, "state.sqlite")
			scopeMust(t, os.WriteFile(live, tc.live, 0o600))
			cold, ok, err := coldPrivateAccessLiveFile(live)
			scopeMust(t, err)
			if !ok {
				t.Fatal("cold live file was not eligible")
			}
			same, err := streamComparePrivateAccessBackup(context.Background(), path, cold, compressedSum, tc.decoded)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("stream compare error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			scopeMust(t, err)
			if same != tc.same {
				t.Fatalf("stream compare = %v, want %v", same, tc.same)
			}
			entries, err := os.ReadDir(dir)
			scopeMust(t, err)
			if len(entries) != 1 {
				t.Fatalf("stream compare wrote files: %v", entries)
			}
			scopeMust(t, cold.unchanged())
		})
	}
	t.Run("compressed file changed after checksums", func(t *testing.T) {
		live := filepath.Join(t.TempDir(), "state.sqlite")
		scopeMust(t, os.WriteFile(live, payload, 0o600))
		cold, _, err := coldPrivateAccessLiveFile(live)
		scopeMust(t, err)
		if _, err := streamComparePrivateAccessBackup(context.Background(), path, cold, strings.Repeat("0", 64), decodedSum); err == nil || !strings.Contains(err.Error(), "changed during verification") {
			t.Fatalf("stale compressed checksum: %v", err)
		}
	})
	t.Run("pending WAL is not cold", func(t *testing.T) {
		live := filepath.Join(t.TempDir(), "state.sqlite")
		scopeMust(t, os.WriteFile(live, payload, 0o600))
		scopeMust(t, os.WriteFile(live+"-wal", []byte("frame"), 0o600))
		if _, ok, err := coldPrivateAccessLiveFile(live); err != nil || ok {
			t.Fatalf("live file with WAL bytes eligible=%v err=%v", ok, err)
		}
	})
}
