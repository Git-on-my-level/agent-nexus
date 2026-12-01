package blob

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type FilesystemBackend struct{ localBackend }
type ObjectStoreBackend struct{ localBackend }

func NewFilesystemBackend(rootDir string) *FilesystemBackend {
	return &FilesystemBackend{localBackend{rootDir: rootDir, tempPrefix: ".cas-"}}
}

func NewObjectStoreBackend(rootDir string) *ObjectStoreBackend {
	return &ObjectStoreBackend{localBackend{rootDir: rootDir, tempPrefix: ".obj-", sharded: true}}
}

type localBackend struct {
	rootDir, tempPrefix string
	sharded             bool
}

func (b *localBackend) LocalRoot() string { return b.rootDir }

func (b *localBackend) blobPath(hash string) string {
	if b.sharded {
		return contentAddressedFilesystemPath(b.rootDir, hash)
	}
	return filepath.Join(b.rootDir, hash)
}

func (b *localBackend) Write(ctx context.Context, hash string, data []byte) (StagedWrite, error) {
	file, err := b.stage()
	if err != nil {
		return nil, err
	}
	_, err = file.Write(data)
	return b.finishStage(ctx, file, hash, int64(len(data)), err)
}

func (b *localBackend) WriteStream(ctx context.Context, src io.Reader, maxBytes int64) (string, int64, StagedWrite, error) {
	file, err := b.stage()
	if err != nil {
		return "", 0, nil, err
	}
	hasher := newSHA256Hasher()
	n, err := streamToWriterAndHash(file, src, hasher, maxBytes)
	hash := sha256HexDigest(hasher)
	staged, err := b.finishStage(ctx, file, hash, n, err)
	if err != nil {
		return "", 0, nil, err
	}
	return hash, n, staged, nil
}

func (b *localBackend) stage() (*os.File, error) {
	if err := os.MkdirAll(b.rootDir, 0o755); err != nil {
		return nil, err
	}
	return os.CreateTemp(b.rootDir, b.tempPrefix+"*")
}

func (b *localBackend) finishStage(ctx context.Context, file *os.File, hash string, size int64, err error) (StagedWrite, error) {
	rawPath := file.Name()
	staged := &filesystemStagedWrite{tempPath: rawPath, finalPath: b.blobPath(hash)}
	defer file.Close()
	if err == nil {
		var packedPath string
		packedPath, _, _, err = preparePackedBlob(ctx, file, size, b.tempPrefix, "")
		if packedPath != "" {
			_ = file.Close()
			_ = os.Remove(rawPath)
			staged.tempPath = packedPath
		}
	}
	if err == nil && staged.tempPath == rawPath {
		err = file.Chmod(0o644)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		_ = file.Close()
		return nil, errors.Join(err, staged.Cleanup())
	}
	return staged, nil
}

func (b *localBackend) OpenReadStream(ctx context.Context, hash string) (io.ReadCloser, int64, error) {
	return OpenLocalFile(ctx, b.blobPath(hash), hash)
}

func (b *localBackend) Read(ctx context.Context, hash string) ([]byte, error) {
	stream, _, err := b.OpenReadStream(ctx, hash)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	return io.ReadAll(contextReader{ctx, stream})
}

func (b *localBackend) Exists(_ context.Context, hash string) (bool, error) {
	info, err := os.Stat(b.blobPath(hash))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil && !info.IsDir(), err
}

func (b *localBackend) Stat(ctx context.Context, hash string) (Stat, error) {
	file, info, err := openRegularBlob(b.blobPath(hash))
	if err != nil {
		return Stat{}, err
	}
	defer file.Close()
	_, size, err := inspectBlob(ctx, file, info.Size(), hash)
	return Stat{Bytes: size}, err
}

func (b *localBackend) Usage(_ context.Context) (Usage, error) {
	return usageForRoot(b.rootDir, b.tempPrefix, compressionTempPrefix)
}

func (b *localBackend) Delete(_ context.Context, hash string) error {
	err := os.Remove(b.blobPath(hash))
	if errors.Is(err, os.ErrNotExist) {
		return ErrBlobNotFound
	}
	return err
}

type filesystemStagedWrite struct {
	tempPath, finalPath string
}

func (w *filesystemStagedWrite) Promote() error {
	if w.tempPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(w.finalPath), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(w.finalPath); err == nil {
		return w.Cleanup()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(w.tempPath, w.finalPath); err != nil {
		if _, statErr := os.Stat(w.finalPath); statErr == nil {
			return w.Cleanup()
		}
		return err
	}
	w.tempPath = ""
	return nil
}

func (w *filesystemStagedWrite) Cleanup() error {
	if w.tempPath == "" {
		return nil
	}
	err := os.Remove(w.tempPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	w.tempPath = ""
	return nil
}
