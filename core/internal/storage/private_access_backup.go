package storage

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

const DefaultPrivateAccessBackupMaxAge = 24 * time.Hour

type PrivateAccessBackup struct {
	ID             string               `json:"id"`
	SHA256         string               `json:"sha256"`
	ManifestSHA256 string               `json:"manifest_sha256"`
	CreatedAt      time.Time            `json:"created_at"`
	SnapshotSHA256 string               `json:"snapshot_sha256,omitempty"`
	RecoveryPoint  *PrivateAccessBackup `json:"pre_168_recovery_point,omitempty"`
	bundlePath     string
}

// verifyPrivateAccessBackup uses the manifest and SHA256SUMS contract shared by
// hosted backup verification and restore. Never execute the manifest, open the
// archived database for writing, or run retention.
func verifyPrivateAccessBackup(ctx context.Context, workspaceRoot, bundle string, now time.Time, maxAge time.Duration) (PrivateAccessBackup, error) {
	return verifyPrivateAccessBackupAgainst(ctx, workspaceRoot, bundle, now, maxAge, nil)
}

func verifyPrivateAccessBackupAgainst(ctx context.Context, workspaceRoot, bundle string, now time.Time, maxAge time.Duration, live *sql.Tx) (PrivateAccessBackup, error) {
	return verifyPrivateAccessBundle(ctx, workspaceRoot, bundle, now, maxAge, live, false)
}

func verifyPrivateAccessBundle(ctx context.Context, workspaceRoot, bundle string, now time.Time, maxAge time.Duration, live *sql.Tx, pre168 bool) (PrivateAccessBackup, error) {
	var proof PrivateAccessBackup
	if maxAge <= 0 {
		return proof, errors.New("backup maximum age must be positive")
	}
	root, err := canonicalPrivateAccessPath(workspaceRoot)
	if err != nil {
		return proof, err
	}
	if bundle == "" {
		bundle, err = latestPrivateAccessBackup(root)
		if err != nil {
			return proof, err
		}
	}
	bundle, err = canonicalPrivateAccessPath(bundle)
	if err != nil {
		return proof, err
	}
	hashes, err := verifyPrivateAccessBackupChecksums(ctx, bundle)
	if err != nil {
		return proof, err
	}
	manifest, err := readPrivateAccessBackupManifest(bundle, hashes)
	if err != nil {
		return proof, err
	}
	if manifest["SOURCE_WORKSPACE_ROOT"] != root {
		return proof, errors.New("backup belongs to a different workspace")
	}
	when, err := time.Parse(time.RFC3339Nano, manifest["CREATED_AT"])
	if err != nil || when.After(now) || (!pre168 && now.Sub(when) > maxAge) {
		return proof, errors.New("backup timestamp is invalid, stale or future dated")
	}
	database := manifest["SQLITE_BACKUP_PATH"]
	if (database != "workspace/state.sqlite" && database != "workspace/state.sqlite.zst") || hashes[database] == "" {
		return proof, errors.New("backup database is missing from the checksum inventory")
	}
	path := filepath.Join(bundle, filepath.FromSlash(database))
	if err := checkPrivateAccessBackupSidecars(strings.TrimSuffix(path, ".zst")); err != nil {
		return proof, err
	}
	rawPath, cleanup, err := privateAccessBackupSQLite(ctx, path)
	if err != nil {
		return proof, err
	}
	defer cleanup()
	backupFile, err := os.Stat(rawPath)
	if err != nil {
		return proof, err
	}
	liveFile, err := os.Stat(NewLayout(root).DatabasePath)
	if err != nil {
		return proof, err
	}
	if os.SameFile(backupFile, liveFile) {
		return proof, errors.New("backup payload is the live workspace database")
	}
	digest, err := privateAccessFileDigest(ctx, rawPath)
	if err != nil {
		return proof, err
	}
	if digest != strings.ToLower(manifest["SQLITE_BACKUP_SHA256"]) {
		return proof, errors.New("backup SQLite payload checksum mismatch")
	}
	if err := verifyPrivateAccessBackupSQLite(ctx, rawPath, manifest); err != nil {
		return proof, err
	}
	if pre168 {
		if err := verifyPre168PrivateAccessFormat(ctx, rawPath); err != nil {
			return proof, err
		}
	}
	snapshot, err := verifyPrivateAccessBackupSnapshot(ctx, live, rawPath)
	if err != nil {
		return proof, err
	}
	if err := checkPrivateAccessBackupSidecars(strings.TrimSuffix(path, ".zst")); err != nil {
		return proof, err
	}
	after, err := privateAccessFileDigest(ctx, rawPath)
	if err != nil || after != digest {
		return proof, errors.New("backup SQLite payload changed during verification")
	}
	id := manifest["BACKUP_RUN_ID"]
	if id == "" {
		id = filepath.Base(bundle)
	}
	return PrivateAccessBackup{
		ID: id, SHA256: digest, ManifestSHA256: hashes["manifest.env"],
		CreatedAt: when, SnapshotSHA256: snapshot, bundlePath: bundle,
	}, nil
}

func canonicalPrivateAccessPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	if resolved != absolute {
		return "", errors.New("backup verification requires paths without symlinks")
	}
	return resolved, nil
}

func latestPrivateAccessBackup(root string) (string, error) {
	parent := root
	if filepath.Base(root) == "workspace" {
		parent = filepath.Dir(root)
	}
	dir := filepath.Join(parent, "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("find latest backup: %w", err)
	}
	var newest string
	var modified time.Time
	for _, entry := range entries {
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return "", err
		}
		if newest == "" || info.ModTime().After(modified) || info.ModTime().Equal(modified) && entry.Name() > newest {
			newest, modified = entry.Name(), info.ModTime()
		}
	}
	if newest == "" {
		return "", errors.New("no local backup bundle found")
	}
	return filepath.Join(dir, newest), nil
}

func verifyPrivateAccessBackupChecksums(ctx context.Context, bundle string) (map[string]string, error) {
	const checksumFile = "SHA256SUMS"
	path := filepath.Join(bundle, checksumFile)
	file, err := openPrivateAccessBackupFile(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	hashes := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) < 67 || (line[64:66] != "  " && line[64:66] != " *") {
			return nil, errors.New("invalid backup checksum entry")
		}
		expected, name := strings.ToLower(line[:64]), line[66:]
		if _, err := hex.DecodeString(expected); err != nil || !fs.ValidPath(name) || name == "." || name == checksumFile || hashes[name] != "" {
			return nil, errors.New("unsafe or duplicate backup checksum entry")
		}
		digest, err := privateAccessFileDigest(ctx, filepath.Join(bundle, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		if digest != expected {
			return nil, errors.New("backup bundle checksum mismatch")
		}
		hashes[name] = digest
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	err = filepath.WalkDir(bundle, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(bundle, path)
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() || relative != checksumFile && hashes[filepath.ToSlash(relative)] == "" {
			return errors.New("backup bundle contains an unsafe or unchecksummed file")
		}
		return nil
	})
	return hashes, err
}

func openPrivateAccessBackupFile(path string) (*os.File, error) {
	if _, err := canonicalPrivateAccessPath(path); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("backup entry must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		file.Close()
		return nil, errors.New("backup entry changed while opening")
	}
	return file, nil
}

func readPrivateAccessBackupManifest(bundle string, hashes map[string]string) (map[string]string, error) {
	const name = "manifest.env"
	if hashes[name] == "" {
		return nil, errors.New("backup has no checksummed manifest")
	}
	file, err := openPrivateAccessBackupFile(filepath.Join(bundle, name))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	h := sha256.New()
	scanner := bufio.NewScanner(io.TeeReader(file, h))
	fields := map[string]string{}
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if _, exists := fields[key]; !ok || key == "" || exists {
			return nil, errors.New("invalid backup manifest record")
		}
		if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") && len(value) >= 2 {
			value = strings.ReplaceAll(value[1:len(value)-1], "'\\''", "'")
		}
		fields[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != hashes[name] {
		return nil, errors.New("backup manifest changed during verification")
	}
	return fields, nil
}

type privateAccessBackupReader struct {
	context.Context
	io.Reader
}

func (reader privateAccessBackupReader) Read(data []byte) (int, error) {
	if err := reader.Err(); err != nil {
		return 0, err
	}
	return reader.Reader.Read(data)
}

func privateAccessFileDigest(ctx context.Context, path string) (string, error) {
	file, err := openPrivateAccessBackupFile(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, privateAccessBackupReader{ctx, file}); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func privateAccessBackupSQLite(ctx context.Context, path string) (string, func(), error) {
	if !strings.HasSuffix(path, ".zst") {
		return path, func() {}, nil
	}
	source, err := openPrivateAccessBackupFile(path)
	if err != nil {
		return "", nil, err
	}
	defer source.Close()
	reader, err := zstd.NewReader(privateAccessBackupReader{ctx, source}, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return "", nil, err
	}
	defer reader.Close()
	file, err := os.CreateTemp("", "anx-backup-verification-*.sqlite")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	_, copyErr := io.Copy(file, privateAccessBackupReader{ctx, reader})
	if err := errors.Join(copyErr, file.Close()); err != nil {
		cleanup()
		return "", nil, err
	}
	return file.Name(), cleanup, nil
}

func checkPrivateAccessBackupSidecars(path string) error {
	// Immutable reads cannot create backup WAL/shm files. An archived journal
	// with pending bytes would make those bytes invisible to immutable mode.
	for _, suffix := range []string{"-wal", "-journal"} {
		if file, err := os.Lstat(path + suffix); err == nil && (!file.Mode().IsRegular() || file.Size() > 0) {
			return fmt.Errorf("backup SQLite payload has a nonempty or unsafe %s file", suffix)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func openImmutablePrivateAccessDB(path string) (*sql.DB, error) {
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
	return sql.Open("sqlite", uri.String())
}

func verifyPrivateAccessBackupSQLite(ctx context.Context, path string, record map[string]string) error {
	if err := checkPrivateAccessBackupSidecars(path); err != nil {
		return err
	}
	db, err := openImmutablePrivateAccessDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := verifySQLiteCheck(ctx, db, "PRAGMA integrity_check"); err != nil {
		return errors.New("backup SQLite integrity_check failed")
	}
	for _, field := range []struct{ name, query string }{
		{"SQLITE_SCHEMA_VERSION", "PRAGMA schema_version"},
		{"SQLITE_USER_VERSION", "PRAGMA user_version"},
		{"ARTIFACT_COUNT", "SELECT count(*) FROM artifacts"},
		{"AGENT_COUNT", "SELECT count(*) FROM agents"},
		{"INVITE_COUNT", "SELECT count(*) FROM auth_invites"},
		{"DOCUMENT_COUNT", "SELECT count(*) FROM documents"},
		{"DOCUMENT_REVISION_COUNT", "SELECT count(*) FROM document_revisions"},
	} {
		want, err := strconv.ParseInt(record[field.name], 10, 64)
		if err != nil || want < 0 {
			return fmt.Errorf("backup manifest is missing a valid %s", field.name)
		}
		var got int64
		if err := db.QueryRowContext(ctx, field.query).Scan(&got); err != nil || got != want {
			return fmt.Errorf("backup SQLite metadata does not match %s", field.name)
		}
	}
	return nil
}
