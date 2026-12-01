package blob

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// LocalRewrite is prepared and fsynced outside the SQLite writer lock. Keep
// the source descriptor open so its inode cannot be reused before Publish.
type LocalRewrite struct {
	path, temp    string
	source        *os.File
	info          os.FileInfo
	Before, After int64
}

func PrepareLocalRewrite(ctx context.Context, path, hash string) (*LocalRewrite, int64, bool, error) {
	source, info, err := openRegularBlob(path)
	if errors.Is(err, ErrBlobNotFound) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	temp, after, bytesRead, mismatch, err := preparePackedBlob(ctx, source, info.Size(), compressionTempPrefix, hash)
	if err != nil || temp == "" {
		source.Close()
		return nil, bytesRead, mismatch, err
	}
	rewrite := &LocalRewrite{path: path, temp: temp, source: source, info: info, Before: info.Size(), After: after}
	bytesRead += after // Validation reads the packed file once.
	stream, _, err := OpenLocalFile(ctx, temp, "")
	if err != nil {
		rewrite.Close()
		return nil, bytesRead, false, err
	}
	digest := newSHA256Hasher()
	_, err = io.Copy(digest, contextReader{ctx, stream})
	stream.Close()
	if err != nil || sha256HexDigest(digest) != hash {
		rewrite.Close()
		return nil, bytesRead, err == nil, err
	}
	return rewrite, bytesRead, false, nil
}

// Publish must run under the workspace SQLite writer lock shared by GC and
// promotion. The fresh stat prevents a purge between preparation and publish
// from resurrecting an object, including if it was recreated in the meantime.
func (r *LocalRewrite) Publish() (bool, error) {
	info, err := os.Lstat(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !os.SameFile(r.info, info) || r.info.Size() != info.Size() || !r.info.ModTime().Equal(info.ModTime()) {
		return false, nil
	}
	if err := os.Rename(r.temp, r.path); err != nil {
		return false, err
	}
	r.temp = ""
	return true, nil
}

// SyncDirectory makes the replacement durable after releasing the writer lock.
func (r *LocalRewrite) SyncDirectory() error {
	dir, err := os.Open(filepath.Dir(r.path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (r *LocalRewrite) Close() {
	_ = r.source.Close()
	if r.temp != "" {
		_ = os.Remove(r.temp)
	}
}
