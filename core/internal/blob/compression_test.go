package blob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"agent-nexus-core/internal/storagecodec"
)

func TestLocalCompressionReadPathsAndModes(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	for _, sharded := range []bool{false, true} {
		t.Run(fmt.Sprintf("sharded=%t", sharded), func(t *testing.T) {
			root := t.TempDir()
			var backend Backend = NewFilesystemBackend(root)
			locate := func(hash string) string { return filepath.Join(root, hash) }
			if sharded {
				backend = NewObjectStoreBackend(root)
				locate = func(hash string) string { return contentAddressedFilesystemPath(root, hash) }
			}
			random := make([]byte, 2048)
			rand.New(rand.NewSource(1)).Read(random)
			for _, tc := range []struct {
				name, mode     string
				data           []byte
				stream, packed bool
			}{
				{"packed-data", "on", bytes.Repeat([]byte("sample"), 200), false, true},
				{"packed-stream", "on", bytes.Repeat([]byte("input stream"), 40000), true, true},
				{"threshold", "on", bytes.Repeat([]byte("q"), 511), false, false},
				{"no-gain", "on", random, true, false},
				{"magic-collision", "on", []byte(storagecodec.BlobMagic + "legacy"), true, true},
				{"off-raw", "off", bytes.Repeat([]byte("off"), 1024), false, false},
				{"read-only-raw", "read-only", bytes.Repeat([]byte("ro"), 1024), true, false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Setenv("ANX_STORAGE_COMPRESSION", tc.mode)
					hash := fmt.Sprintf("%x", sha256.Sum256(tc.data))
					var staged StagedWrite
					var err error
					if tc.stream {
						var got string
						var size int64
						got, size, staged, err = backend.WriteStream(ctx, bytes.NewReader(tc.data), int64(len(tc.data))+1)
						if got != hash || size != int64(len(tc.data)) {
							t.Fatalf("stream identity = %s, %d, %v", got, size, err)
						}
					} else {
						staged, err = backend.Write(ctx, hash, tc.data)
					}
					if err != nil {
						t.Fatal(err)
					}
					defer staged.Cleanup()
					if err := staged.Promote(); err != nil {
						t.Fatal(err)
					}
					onDisk, err := os.ReadFile(locate(hash))
					if err != nil || bytes.HasPrefix(onDisk, []byte(storagecodec.BlobMagic)) != tc.packed {
						t.Fatalf("stored %d bytes with error %v", len(onDisk), err)
					}
					for _, mode := range []string{"off", "read-only", "on"} {
						t.Setenv("ANX_STORAGE_COMPRESSION", mode)
						checkLocalBlobReaders(t, backend, hash, tc.data)
					}
				})
			}
		})
	}
}

func TestLocalCompressionLegacyCollisionAndHardlink(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	root := t.TempDir()
	backend := NewFilesystemBackend(root)
	data := []byte(storagecodec.BlobMagic + "legacy raw file")
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	path := filepath.Join(root, hash)
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), hash)
	if err := os.Link(path, bundle); err != nil {
		t.Fatal(err)
	}
	checkLocalBlobReaders(t, backend, hash, data)
	rewrite, mismatch, err := PrepareLocalRewrite(ctx, path, hash)
	if err != nil || mismatch || rewrite == nil {
		t.Fatalf("prepare legacy collision = %v, %v, %v", rewrite, mismatch, err)
	}
	defer rewrite.Close()
	if published, err := rewrite.Publish(); err != nil || !published {
		t.Fatalf("publish = %t, %v", published, err)
	}
	if err := rewrite.SyncDirectory(); err != nil {
		t.Fatal(err)
	}
	checkLocalBlobReaders(t, backend, hash, data)
	if retained, err := os.ReadFile(bundle); err != nil || !bytes.Equal(retained, data) {
		t.Fatalf("hardlinked backup changed: %q, %v", retained, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("original mode changed: %v, %v", info, err)
	}
}

func checkLocalBlobReaders(t *testing.T, backend Backend, hash string, want []byte) {
	t.Helper()
	ctx := context.Background()
	if got, err := backend.Read(ctx, hash); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("Read = %d bytes, %v", len(got), err)
	}
	stream, size, err := backend.OpenReadStream(ctx, hash)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(stream)
	stream.Close()
	if err != nil || size != int64(len(want)) || !bytes.Equal(got, want) {
		t.Fatalf("OpenReadStream = %d bytes, size %d, %v", len(got), size, err)
	}
	if stat, err := backend.Stat(ctx, hash); err != nil || stat.Bytes != size {
		t.Fatalf("Stat = %v, %v", stat, err)
	}
	if exists, err := backend.Exists(ctx, hash); err != nil || !exists {
		t.Fatalf("Exists = %t, %v", exists, err)
	}
}
