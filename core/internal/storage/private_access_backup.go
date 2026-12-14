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
)

// PrivateAccessBackup is the verified identity of a hosted backup bundle.
type PrivateAccessBackup struct {
	ID             string    `json:"id"`
	SHA256         string    `json:"sha256"`
	ManifestSHA256 string    `json:"manifest_sha256"`
	CreatedAt      time.Time `json:"created_at"`
	SnapshotSHA256 string    `json:"snapshot_sha256,omitempty"`
	SourceRoot     string    `json:"source_root,omitempty"`
}

// privateAccessBundleCheck verifies a bundle with the manifest and SHA256SUMS
// contract shared by hosted backup verification and restore. It never
// executes the manifest or opens the archived database for writing.
type privateAccessBundleCheck struct {
	root   string // live workspace root
	bundle string
	now    time.Time
	// live, when set, must have the same snapshot digest as the bundle.
	live *sql.Tx
	// foreignSource accepts a bundle recorded for another workspace
	// directory. Callers require live so the content digest still matches.
	foreignSource  bool
	fastColdBundle bool
	// format checks the archived database before its snapshot is hashed.
	format func(context.Context, string) error
}

func verifyPrivateAccessBundle(ctx context.Context, check privateAccessBundleCheck) (PrivateAccessBackup, error) {
	var proof PrivateAccessBackup
	if check.foreignSource && check.live == nil {
		return proof, errors.New("a restored bundle can only be verified against the live workspace content")
	}
	root, err := canonicalPrivateAccessPath(check.root)
	if err != nil {
		return proof, err
	}
	bundle, err := canonicalPrivateAccessPath(check.bundle)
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
	if manifest["SOURCE_WORKSPACE_ROOT"] != root && (!check.foreignSource || check.fastColdBundle) {
		return proof, errors.New("backup belongs to a different workspace directory (use --restored after restoring this bundle)")
	}
	when, err := time.Parse(time.RFC3339Nano, manifest["CREATED_AT"])
	if err != nil || when.After(check.now) {
		return proof, errors.New("backup timestamp is invalid or future dated")
	}
	database := manifest["SQLITE_BACKUP_PATH"]
	if (database != "workspace/state.sqlite" && database != "workspace/state.sqlite.zst") || hashes[database] == "" {
		return proof, errors.New("backup database is missing from the checksum inventory")
	}
	path := filepath.Join(bundle, filepath.FromSlash(database))
	if err := checkPrivateAccessBackupSidecars(strings.TrimSuffix(path, ".zst")); err != nil {
		return proof, err
	}
	if check.fastColdBundle {
		if err := requireNoColdSidecars(strings.TrimSuffix(path, ".zst")); err != nil {
			return proof, err
		}
	}
	wantDigest := strings.ToLower(manifest["SQLITE_BACKUP_SHA256"])
	// A cold bundle of the stopped workspace decodes to the live file itself.
	// Prove that by streaming, then verify the live file with zero scratch.
	cold, streamed, err := streamPrivateAccessBackupCold(ctx, check, path, NewLayout(root).DatabasePath, hashes[database], wantDigest)
	if err != nil {
		return proof, err
	}
	rawPath, digest := cold.path, wantDigest
	if !streamed {
		if check.fastColdBundle {
			return proof, errors.New("--fast-cold-bundle requires a byte-identical cold .zst backup of the stopped workspace without pending WAL or journal bytes")
		}
		var cleanup func()
		rawPath, cleanup, err = privateAccessBackupSQLite(ctx, path)
		if err != nil {
			return proof, err
		}
		defer cleanup()
		if digest, err = privateAccessMaterializedDigest(ctx, root, rawPath); err != nil {
			return proof, err
		}
		if digest != wantDigest {
			return proof, errors.New("backup SQLite payload checksum mismatch")
		}
	}
	if err := verifyPrivateAccessBackupSQLite(ctx, rawPath, manifest, check.fastColdBundle); err != nil {
		return proof, err
	}
	if check.format != nil {
		if err := check.format(ctx, rawPath); err != nil {
			return proof, err
		}
	}
	// The streamed payload is the live file, so its digest is the live
	// snapshot digest; the materialized copy is compared with the live tx.
	live := check.live
	if streamed {
		live = nil
	}
	var snapshot string
	if check.fastColdBundle {
		// The retirement journal records the proof type. Recovery pins
		// continue to require a logical snapshot digest.
		snapshot = "cold-byte-identical:" + digest
		if err := requireNoColdSidecars(strings.TrimSuffix(path, ".zst")); err != nil {
			return proof, err
		}
	} else {
		snapshot, err = verifyPrivateAccessBackupSnapshot(ctx, live, rawPath)
		if err != nil {
			return proof, err
		}
	}
	if err := checkPrivateAccessBackupSidecars(strings.TrimSuffix(path, ".zst")); err != nil {
		return proof, err
	}
	if streamed {
		if err := cold.unchanged(); err != nil {
			return proof, err
		}
	} else if after, err := privateAccessFileDigest(ctx, rawPath); err != nil || after != digest {
		return proof, errors.New("backup SQLite payload changed during verification")
	}
	id := manifest["BACKUP_RUN_ID"]
	if id == "" {
		id = filepath.Base(bundle)
	}
	return PrivateAccessBackup{
		ID: id, SHA256: digest, ManifestSHA256: hashes["manifest.env"],
		CreatedAt: when, SnapshotSHA256: snapshot, SourceRoot: manifest["SOURCE_WORKSPACE_ROOT"],
	}, nil
}

// streamPrivateAccessBackupCold attempts the zero-scratch verification of a
// zstd payload against the stopped live database. It needs the live write
// transaction (which holds the writer and proves the snapshot is the live
// state) and a live file without WAL or journal bytes.
func streamPrivateAccessBackupCold(ctx context.Context, check privateAccessBundleCheck, path, livePath, wantCompressed, wantDecoded string) (privateAccessColdFile, bool, error) {
	if check.live == nil || !strings.HasSuffix(path, ".zst") {
		return privateAccessColdFile{}, false, nil
	}
	cold, ok, err := coldPrivateAccessLiveFile(livePath)
	if err != nil || !ok {
		return cold, false, err
	}
	if check.fastColdBundle {
		if err := cold.unchanged(); err != nil {
			return cold, false, err
		}
	}
	same, err := streamComparePrivateAccessBackup(ctx, path, cold, wantCompressed, wantDecoded)
	if err != nil || !same {
		return cold, false, err
	}
	return cold, true, cold.unchanged()
}

func privateAccessMaterializedDigest(ctx context.Context, root, rawPath string) (string, error) {
	backupFile, err := os.Stat(rawPath)
	if err != nil {
		return "", err
	}
	liveFile, err := os.Stat(NewLayout(root).DatabasePath)
	if err != nil {
		return "", err
	}
	if os.SameFile(backupFile, liveFile) {
		return "", errors.New("backup payload is the live workspace database")
	}
	return privateAccessFileDigest(ctx, rawPath)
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

func verifyPrivateAccessBackupSQLite(ctx context.Context, path string, record map[string]string, fast bool) error {
	if err := checkPrivateAccessBackupSidecars(path); err != nil {
		return err
	}
	db, err := openImmutablePrivateAccessDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	if !fast {
		if err := verifyBackupSQLiteCheck(ctx, db, "PRAGMA integrity_check"); err != nil {
			return errors.New("backup SQLite integrity_check failed")
		}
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

func verifyBackupSQLiteCheck(ctx context.Context, db *sql.DB, pragma string) error {
	rows, err := db.QueryContext(ctx, pragma)
	if err != nil {
		return err
	}
	defer rows.Close()
	var check string
	if !rows.Next() {
		return errors.Join(errors.New("SQLite check returned no result"), rows.Err())
	}
	if err := rows.Scan(&check); err != nil {
		return err
	}
	if check != "ok" || rows.Next() {
		return errors.New("SQLite check reported corruption")
	}
	return rows.Err()
}

func requireNoColdSidecars(path string) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return err
			}
			return fmt.Errorf("--fast-cold-bundle requires a stopped database without a %s sidecar", suffix)
		}
	}
	return nil
}
