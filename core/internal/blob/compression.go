package blob

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"agent-nexus-core/internal/storagecodec"

	"github.com/klauspost/compress/zstd"
)

const compressionTempPrefix = ".anxz-"

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

var blobEncoders sync.Pool

// A marked file is already packed or an ambiguous legacy blob. The backfill
// leaves both in place and never reads beyond the marker to classify them.
func probeBlobMarker(file *os.File) (bool, int64, error) {
	var magic [len(storagecodec.BlobMagic)]byte
	n, err := file.ReadAt(magic[:], 0)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return string(magic[:n]) == storagecodec.BlobMagic, int64(n), err
}

// preparePackedBlob reads a raw staging file or a legacy live descriptor. A
// nonempty expectedHash enables digest verification for the backfill.
func preparePackedBlob(ctx context.Context, raw *os.File, size int64, prefix, expectedHash string) (path string, packedBytes, bytesRead int64, mismatch bool, err error) {
	mode, err := storagecodec.Environment()
	if err != nil || mode != storagecodec.On {
		return "", 0, 0, false, err
	}
	collision, bytesRead, err := probeBlobMarker(raw)
	if err != nil || (expectedHash != "" && collision) {
		return "", 0, bytesRead, false, err
	}
	if !collision && size < storagecodec.BlobThreshold {
		return "", 0, bytesRead, false, nil
	}
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		return "", 0, bytesRead, false, err
	}
	packed, err := os.CreateTemp(filepath.Dir(raw.Name()), prefix+"*")
	if err != nil {
		return "", 0, bytesRead, false, err
	}
	defer func() {
		_ = packed.Close()
		if path == "" {
			_ = os.Remove(packed.Name())
		}
	}()
	if _, err := packed.WriteString(storagecodec.BlobMagic); err != nil {
		return "", 0, bytesRead, false, err
	}
	enc, _ := blobEncoders.Get().(*zstd.Encoder)
	if enc == nil {
		enc, err = zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithSingleSegment(true))
		if err != nil {
			return "", 0, bytesRead, false, err
		}
	}
	enc.ResetContentSize(packed, size)
	var dst io.Writer = enc
	digest := newSHA256Hasher()
	if expectedHash != "" {
		dst = io.MultiWriter(enc, digest)
	}
	n, copyErr := io.Copy(dst, contextReader{ctx, raw})
	bytesRead += n
	closeErr := enc.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", 0, bytesRead, false, err
	}
	blobEncoders.Put(enc)
	if expectedHash != "" && sha256HexDigest(digest) != expectedHash {
		return "", 0, bytesRead, true, nil
	}
	info, err := packed.Stat()
	if err != nil {
		return "", 0, bytesRead, false, err
	}
	if !collision && !storagecodec.SavesEnough(size, info.Size()) {
		return "", 0, bytesRead, false, nil
	}
	permissions := os.FileMode(0o644)
	if expectedHash != "" {
		info, err := raw.Stat()
		if err != nil {
			return "", 0, bytesRead, false, err
		}
		permissions = info.Mode().Perm()
	}
	if err := packed.Chmod(permissions); err != nil {
		return "", 0, bytesRead, false, err
	}
	if err := packed.Sync(); err != nil {
		return "", 0, bytesRead, false, err
	}
	if err := packed.Close(); err != nil {
		return "", 0, bytesRead, false, err
	}
	return packed.Name(), info.Size(), bytesRead, false, nil
}
