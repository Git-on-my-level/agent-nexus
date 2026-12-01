package blob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"agent-nexus-core/internal/storagecodec"

	"github.com/klauspost/compress/zstd"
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
				{"on", "on", bytes.Repeat([]byte("unchanged in phase one"), 1024), false, storagecodec.StorageCompressionPhase2},
				{"threshold", "on", bytes.Repeat([]byte("q"), 511), false, false},
				{"no-gain", "on", random, true, false},
				{"magic-collision", "on", []byte(storagecodec.BlobMagic + "legacy"), true, true},
				{"off-raw", "off", bytes.Repeat([]byte("off"), 1024), false, false},
				{"read-only-raw", "read-only", bytes.Repeat([]byte("ro"), 1024), true, false},
				{"default-raw", "", bytes.Repeat([]byte("default"), 1024), false, false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if tc.packed && !storagecodec.StorageCompressionPhase2 {
						t.Skip("local blob packing ships in phase 2")
					}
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
					if err != nil || (tc.packed && !bytes.HasPrefix(onDisk, []byte(storagecodec.BlobMagic))) || (!tc.packed && !bytes.Equal(onDisk, tc.data)) {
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
	checkLocalBlobReaders(t, backend, hash, data)
	if !storagecodec.StorageCompressionPhase2 {
		t.Skip("local blob rewrites ship in phase 2")
	}
	rewrite, read, mismatch, err := PrepareLocalRewrite(ctx, path, hash)
	if err != nil || mismatch || rewrite != nil || read != int64(len(storagecodec.BlobMagic)) {
		t.Fatalf("probe legacy collision = %v, bytes read %d, %t, %v", rewrite, read, mismatch, err)
	}
	data = bytes.Repeat([]byte("legacy compressible payload"), 100)
	hash = fmt.Sprintf("%x", sha256.Sum256(data))
	path = filepath.Join(root, hash)
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), hash)
	if err := os.Link(path, bundle); err != nil {
		t.Fatal(err)
	}
	rewrite, _, mismatch, err = PrepareLocalRewrite(ctx, path, hash)
	if err != nil || mismatch || rewrite == nil {
		t.Fatalf("prepare legacy blob = %v, %v, %v", rewrite, mismatch, err)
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

func TestLocalCompressionRejectsValidFrameAtWrongAddress(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	backend := NewFilesystemBackend(root)
	data := bytes.Repeat([]byte("payload"), 1024)
	frame := makePackedBlobFixture(t, data)
	if err := os.WriteFile(filepath.Join(root, blobContentHash(data)), frame, 0o644); err != nil {
		t.Fatal(err)
	}
	checkLocalBlobReaders(t, backend, blobContentHash(data), data)
	wrongHash := fmt.Sprintf("%x", sha256.Sum256([]byte("wrong payload")))
	if err := os.WriteFile(filepath.Join(root, wrongHash), frame, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Read(ctx, wrongHash); err == nil {
		t.Fatal("Read accepted a valid frame under the wrong content hash")
	}
	rawHash := fmt.Sprintf("%x", sha256.Sum256(frame))
	if err := os.WriteFile(filepath.Join(root, rawHash), frame, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := backend.Read(ctx, rawHash); err != nil || !bytes.Equal(got, frame) {
		t.Fatalf("Read legacy raw file containing a valid frame = %x, %v", got, err)
	}
	if got, err := backend.Stat(ctx, rawHash); err != nil || got.Bytes != int64(len(data)) {
		t.Fatalf("Stat did not use the frame's content size: %v, %v", got, err)
	}
}

func TestLocalCompressionFirstReadFallbackChecksRawHash(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	backend := NewFilesystemBackend(root)
	data := bytes.Repeat([]byte("payload"), 1024)
	hash := blobContentHash(data)
	path := filepath.Join(root, hash)
	frame := makePackedBlobFixture(t, data)
	// Keep the frame header and remove the first block, so header inspection
	// succeeds but the decoder fails on its first read.
	var header zstd.Header
	if err := header.Decode(frame[len(storagecodec.BlobMagic):]); err != nil {
		t.Fatal(err)
	}
	truncated := frame[:len(storagecodec.BlobMagic)+header.HeaderSize]
	rawHash := blobContentHash(truncated)
	if err := os.WriteFile(filepath.Join(root, rawHash), truncated, 0o644); err != nil {
		t.Fatal(err)
	}
	stream, size, err := backend.OpenReadStream(ctx, rawHash)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	got, err := io.ReadAll(stream)
	if err != nil || size != int64(len(truncated)) || !bytes.Equal(got, truncated) {
		t.Fatalf("legacy raw fallback = %x with size %d, %v", got, size, err)
	}
	if err := os.WriteFile(path, truncated, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := backend.OpenReadStream(ctx, hash); !errors.Is(err, ErrCorruptBlob) {
		t.Fatalf("truncated stream error = %v", err)
	}
	if _, err := backend.Read(ctx, hash); !errors.Is(err, ErrCorruptBlob) {
		t.Fatalf("truncated full read error = %v", err)
	}
}

func makePackedBlobFixture(t *testing.T, data []byte) []byte {
	t.Helper()
	encoder, err := zstd.NewWriter(nil, zstd.WithSingleSegment(true), zstd.WithZeroFrames(true))
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	return encoder.EncodeAll(data, []byte(storagecodec.BlobMagic))
}

func TestLocalCompressionEmptyFrameStreamChecksAddress(t *testing.T) {
	frame := makePackedBlobFixture(t, nil)
	path := filepath.Join(t.TempDir(), "empty-frame")
	if err := os.WriteFile(path, frame, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, payload := range [][]byte{nil, frame} {
		stream, size, err := OpenLocalFile(context.Background(), path, blobContentHash(payload))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(stream)
		stream.Close()
		if err != nil || size != int64(len(payload)) || !bytes.Equal(got, payload) {
			t.Fatalf("expected %d bytes, got %d with size %d, %v", len(payload), len(got), size, err)
		}
	}
}

func TestLocalCompressionRewriteBudgetCountsDecodedBytes(t *testing.T) {
	if !storagecodec.StorageCompressionPhase2 {
		t.Skip("local blob rewrites ship in phase 2")
	}
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	data := bytes.Repeat([]byte("compressible data"), 1024)
	path := filepath.Join(t.TempDir(), "legacy")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	rewrite, read, mismatch, err := PrepareLocalRewrite(context.Background(), path, blobContentHash(data))
	if err != nil || mismatch || rewrite == nil {
		t.Fatalf("prepare blob rewrite = %v, mismatch=%t, %v", rewrite, mismatch, err)
	}
	defer rewrite.Close()
	if want := int64(len(storagecodec.BlobMagic) + 2*len(data)); read != want {
		t.Fatalf("charged %d bytes, want %d", read, want)
	}
}
