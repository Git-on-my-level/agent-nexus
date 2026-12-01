package blob

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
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

type decodedFile struct {
	reader *zstd.Decoder
	file   *os.File
}

func (r *decodedFile) Read(p []byte) (int, error) { return r.reader.Read(p) }
func (r *decodedFile) Close() error {
	r.reader.Close()
	return r.file.Close()
}

func openRegularBlob(path string) (*os.File, os.FileInfo, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrBlobNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		if err == nil {
			err = ErrBlobNotFound
		}
		return nil, nil, err
	}
	return file, info, nil
}

// OpenLocalFile returns exact logical bytes from either local store layout.
// The size is the original content length. Backup tools can copy bytes on
// disk while consumers verifying content addresses open the logical stream.
func OpenLocalFile(ctx context.Context, path, hash string) (io.ReadCloser, int64, error) {
	file, info, err := openRegularBlob(path)
	if err != nil {
		return nil, 0, err
	}
	packed, size, err := inspectBlob(ctx, file, info.Size(), hash)
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	if !packed {
		return file, size, nil
	}
	r, err := zstd.NewReader(contextReader{ctx, file}, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(64<<20))
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	return &decodedFile{r, file}, size, nil
}

// inspectBlob leaves the descriptor at the start of the raw payload or at the
// start of the frame. A legacy payload can contain even a valid frame after
// the magic. Its address proves that the complete original file is raw.
func inspectBlob(ctx context.Context, file *os.File, size int64, hash string) (bool, int64, error) {
	var prefix [len(storagecodec.BlobMagic) + zstd.HeaderMaxSize]byte
	n, err := file.ReadAt(prefix[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, 0, err
	}
	if !bytes.HasPrefix(prefix[:n], []byte(storagecodec.BlobMagic)) {
		return false, size, nil
	}
	if hash != "" {
		digest := newSHA256Hasher()
		if _, err := io.Copy(digest, contextReader{ctx, file}); err != nil {
			return false, 0, err
		}
		if sha256HexDigest(digest) == hash {
			_, err := file.Seek(0, io.SeekStart)
			return false, size, err
		}
	}
	var header zstd.Header
	if err := header.Decode(prefix[len(storagecodec.BlobMagic):n]); err != nil {
		return false, 0, fmt.Errorf("read local blob frame header: %w", err)
	}
	if header.Skippable || !header.HasFCS || header.FrameContentSize > math.MaxInt64 {
		return false, 0, fmt.Errorf("local blob frame has no usable content size")
	}
	_, err = file.Seek(int64(len(storagecodec.BlobMagic)), io.SeekStart)
	return true, int64(header.FrameContentSize), err
}

var blobEncoders sync.Pool

// preparePackedBlob reads a raw staging file or a legacy live descriptor. A
// nonempty expectedHash enables digest verification for the backfill.
func preparePackedBlob(ctx context.Context, raw *os.File, size int64, prefix, expectedHash string) (path string, packedBytes int64, mismatch bool, err error) {
	mode, err := storagecodec.Environment()
	if err != nil {
		return "", 0, false, err
	}
	var magic [len(storagecodec.BlobMagic)]byte
	if _, err := raw.ReadAt(magic[:], 0); err != nil && !errors.Is(err, io.EOF) {
		return "", 0, false, err
	}
	collision := string(magic[:]) == storagecodec.BlobMagic
	if expectedHash != "" && collision {
		isPacked, _, err := inspectBlob(ctx, raw, size, expectedHash)
		if err != nil || isPacked {
			if ctx.Err() != nil {
				return "", 0, false, ctx.Err()
			}
			return "", 0, err != nil, nil
		}
	}
	if !collision && (mode != storagecodec.On || size < storagecodec.BlobThreshold) {
		return "", 0, false, nil
	}
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		return "", 0, false, err
	}
	packed, err := os.CreateTemp(filepath.Dir(raw.Name()), prefix+"*")
	if err != nil {
		return "", 0, false, err
	}
	defer func() {
		_ = packed.Close()
		if path == "" {
			_ = os.Remove(packed.Name())
		}
	}()
	if _, err := packed.WriteString(storagecodec.BlobMagic); err != nil {
		return "", 0, false, err
	}
	enc, _ := blobEncoders.Get().(*zstd.Encoder)
	if enc == nil {
		enc, err = zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithSingleSegment(true))
		if err != nil {
			return "", 0, false, err
		}
	}
	enc.ResetContentSize(packed, size)
	var dst io.Writer = enc
	digest := newSHA256Hasher()
	if expectedHash != "" {
		dst = io.MultiWriter(enc, digest)
	}
	_, copyErr := io.Copy(dst, contextReader{ctx, raw})
	closeErr := enc.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", 0, false, err
	}
	blobEncoders.Put(enc)
	if expectedHash != "" && sha256HexDigest(digest) != expectedHash {
		return "", 0, true, nil
	}
	info, err := packed.Stat()
	if err != nil {
		return "", 0, false, err
	}
	if !collision && !storagecodec.SavesEnough(size, info.Size()) {
		return "", 0, false, nil
	}
	permissions := os.FileMode(0o644)
	if expectedHash != "" {
		info, err := raw.Stat()
		if err != nil {
			return "", 0, false, err
		}
		permissions = info.Mode().Perm()
	}
	if err := packed.Chmod(permissions); err != nil {
		return "", 0, false, err
	}
	if expectedHash != "" {
		if err := packed.Sync(); err != nil {
			return "", 0, false, err
		}
	}
	if err := packed.Close(); err != nil {
		return "", 0, false, err
	}
	return packed.Name(), info.Size(), false, nil
}
