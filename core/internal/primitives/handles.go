package primitives

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"agent-nexus-core/internal/handles"
	"agent-nexus-core/internal/schema"
)

var ErrInvalidResourceRef = errors.New("invalid resource ref")
var ErrHandleAllocation = errors.New("could not allocate unique resource handle")

type ResourceRefInput struct {
	// Type is used for endpoint-implied refs such as GET /topics/{handle}.
	Type string
	// Ref may be a typed ref (topic:roadmap), an endpoint-implied handle, or an internal UUID.
	Ref string
}

type ResolvedResourceRef struct {
	Type         string
	ID           string
	Handle       string
	CanonicalRef string
	FromAlias    bool
}

var resourceTables = map[string]string{
	"topic":    "topics",
	"board":    "boards",
	"card":     "cards",
	"document": "documents",
	"artifact": "artifacts",
	"event":    "events",
	"thread":   "threads",
}

func (s *Store) ResolveResourceRef(ctx context.Context, input ResourceRefInput) (ResolvedResourceRef, error) {
	if s == nil || s.db == nil {
		return ResolvedResourceRef{}, fmt.Errorf("primitives store database is not initialized")
	}
	return resolveResourceRef(ctx, s.db, input)
}

func resolveResourceRef(ctx context.Context, q queryRower, input ResourceRefInput) (ResolvedResourceRef, error) {
	typ := strings.TrimSpace(input.Type)
	value := strings.TrimSpace(input.Ref)
	if value == "" {
		return ResolvedResourceRef{}, ErrInvalidResourceRef
	}
	if strings.Contains(value, ":") {
		prefix, suffix, err := schema.SplitTypedRef(value)
		if err != nil {
			return ResolvedResourceRef{}, fmt.Errorf("%w: %v", ErrInvalidResourceRef, err)
		}
		if typ != "" && typ != prefix {
			return ResolvedResourceRef{}, fmt.Errorf("%w: typed ref %q does not match expected resource type %q", ErrInvalidResourceRef, prefix, typ)
		}
		typ = prefix
		value = suffix
	}
	if typ == "document_revision" || typ == "card_revision" {
		return resolveRevisionResourceRef(ctx, q, typ, value)
	}
	table := resourceTables[typ]
	if table == "" {
		return ResolvedResourceRef{}, fmt.Errorf("%w: unknown resource type %q", ErrInvalidResourceRef, typ)
	}

	normalized := handles.Normalize(value)
	if normalized != "" {
		resolved, err := resolveResourceByColumn(ctx, q, typ, table, "handle", normalized)
		if err == nil {
			return resolved, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return ResolvedResourceRef{}, err
		}

		var id, canonical string
		aliasErr := q.QueryRowContext(ctx,
			`SELECT resource_id, canonical_handle FROM resource_handle_aliases WHERE resource_type = ? AND alias_handle = ?`,
			typ, normalized,
		).Scan(&id, &canonical)
		if aliasErr == nil {
			resolved, err = resolveResourceByColumn(ctx, q, typ, table, "id", id)
			if err != nil {
				return ResolvedResourceRef{}, err
			}
			resolved.FromAlias = true
			if strings.TrimSpace(canonical) != "" {
				resolved.Handle = strings.TrimSpace(canonical)
				resolved.CanonicalRef = typ + ":" + resolved.Handle
			}
			return resolved, nil
		}
		if !errors.Is(aliasErr, sql.ErrNoRows) {
			return ResolvedResourceRef{}, fmt.Errorf("query resource handle alias: %w", aliasErr)
		}
	}

	if handles.IsUUIDLike(value) || rowExistsByID(ctx, q, table, value) {
		resolved, err := resolveResourceByColumn(ctx, q, typ, table, "id", value)
		if err == nil {
			return resolved, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return ResolvedResourceRef{}, err
		}
	}
	return ResolvedResourceRef{}, ErrNotFound
}

func resolveRevisionResourceRef(ctx context.Context, q queryRower, typ, value string) (ResolvedResourceRef, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return ResolvedResourceRef{}, ErrInvalidResourceRef
	}
	if typ == "document_revision" {
		return resolveDocumentRevisionRef(ctx, q, value)
	}
	if typ == "card_revision" {
		return resolveCardRevisionRef(ctx, q, value)
	}
	return ResolvedResourceRef{}, fmt.Errorf("%w: unknown resource type %q", ErrInvalidResourceRef, typ)
}

func resolveDocumentRevisionRef(ctx context.Context, q queryRower, value string) (ResolvedResourceRef, error) {
	if parent, number, ok := splitRevisionHandle(handles.Normalize(value)); ok {
		var revisionID, docHandle string
		var revisionNumber int
		// The computed handle parent-rN routes by its parent (handle or id)
		// and number through the (document_id, revision_number) index; the
		// residual predicate keeps the original computed-handle semantics.
		err := q.QueryRowContext(ctx, `
			SELECT dr.revision_id, COALESCE(d.handle, d.id, dr.document_id), dr.revision_number
			  FROM document_revisions dr
			  LEFT JOIN documents d ON d.id = dr.document_id
			 WHERE dr.document_id IN (SELECT id FROM documents WHERE handle = ? AND handle IS NOT NULL AND trim(handle)<>'' UNION ALL SELECT ?)
			   AND dr.revision_number = ?
			   AND lower(COALESCE(d.handle, d.id, dr.document_id)) = ?`,
			parent, parent, number, parent,
		).Scan(&revisionID, &docHandle, &revisionNumber)
		if err == nil {
			handle := revisionHandle(docHandle, revisionNumber)
			return ResolvedResourceRef{Type: "document_revision", ID: revisionID, Handle: handle, CanonicalRef: "document_revision:" + handle}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return ResolvedResourceRef{}, fmt.Errorf("query document revision by handle: %w", err)
		}
	}

	var docHandle string
	var revisionNumber int
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(d.handle, d.id, dr.document_id), dr.revision_number
		  FROM document_revisions dr
		  LEFT JOIN documents d ON d.id = dr.document_id
		 WHERE dr.revision_id = ?`,
		value,
	).Scan(&docHandle, &revisionNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return ResolvedResourceRef{}, ErrNotFound
	}
	if err != nil {
		return ResolvedResourceRef{}, fmt.Errorf("query document revision by id: %w", err)
	}
	handle := revisionHandle(docHandle, revisionNumber)
	return ResolvedResourceRef{Type: "document_revision", ID: value, Handle: handle, CanonicalRef: "document_revision:" + handle}, nil
}

func resolveCardRevisionRef(ctx context.Context, q queryRower, value string) (ResolvedResourceRef, error) {
	if parent, number, ok := splitRevisionHandle(handles.Normalize(value)); ok {
		var revisionID, cardHandle string
		var revisionNumber int
		err := q.QueryRowContext(ctx, `
			SELECT cr.revision_id, COALESCE(c.handle, c.id), cr.revision_number
			  FROM card_revisions cr
			  JOIN cards c ON c.id = cr.card_id
			 WHERE cr.card_id IN (SELECT id FROM cards WHERE handle = ? AND handle IS NOT NULL AND trim(handle)<>'' UNION ALL SELECT ?)
			   AND cr.revision_number = ?
			   AND lower(COALESCE(c.handle, c.id)) = ?`,
			parent, parent, number, parent,
		).Scan(&revisionID, &cardHandle, &revisionNumber)
		if err == nil {
			handle := revisionHandle(cardHandle, revisionNumber)
			return ResolvedResourceRef{Type: "card_revision", ID: revisionID, Handle: handle, CanonicalRef: "card_revision:" + handle}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return ResolvedResourceRef{}, fmt.Errorf("query card revision by handle: %w", err)
		}
	}

	var cardHandle string
	var revisionNumber int
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(c.handle, c.id), cr.revision_number
		  FROM card_revisions cr
		  JOIN cards c ON c.id = cr.card_id
		 WHERE cr.revision_id = ?`,
		value,
	).Scan(&cardHandle, &revisionNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return ResolvedResourceRef{}, ErrNotFound
	}
	if err != nil {
		return ResolvedResourceRef{}, fmt.Errorf("query card revision by id: %w", err)
	}
	handle := revisionHandle(cardHandle, revisionNumber)
	return ResolvedResourceRef{Type: "card_revision", ID: value, Handle: handle, CanonicalRef: "card_revision:" + handle}, nil
}

func revisionHandle(parentHandle string, revisionNumber int) string {
	return strings.TrimSpace(parentHandle) + "-r" + fmt.Sprintf("%d", revisionNumber)
}

// revisionArtifactDesiredHandle is the artifact handle for a card or document
// revision. It uses the same parent-rN shape as revisionHandle, fitted to
// handles.MaxLength so a long parent keeps the revision suffix.
func revisionArtifactDesiredHandle(parentHandle string, revisionNumber int) string {
	if revisionNumber < 1 {
		revisionNumber = 1
	}
	parent := handles.Normalize(parentHandle)
	if parent == "" {
		parent = "revision"
	}
	return appendHandleSuffix(parent, "-r"+strconv.Itoa(revisionNumber))
}

func resolveResourceByColumn(ctx context.Context, q queryRower, typ, table, column, value string) (ResolvedResourceRef, error) {
	var id string
	var handle sql.NullString
	predicate := column + ` = ?`
	if column == "handle" {
		// Match the partial namespace index, including on a cache-cold point read.
		predicate += ` AND handle IS NOT NULL AND trim(handle)<>''`
	}
	err := q.QueryRowContext(ctx, `SELECT id, handle FROM `+table+` WHERE `+predicate, value).Scan(&id, &handle)
	if errors.Is(err, sql.ErrNoRows) {
		return ResolvedResourceRef{}, ErrNotFound
	}
	if err != nil {
		return ResolvedResourceRef{}, fmt.Errorf("query %s by %s: %w", typ, column, err)
	}
	h := strings.TrimSpace(handle.String)
	canonical := typ + ":" + id
	if h != "" {
		canonical = typ + ":" + h
	}
	return ResolvedResourceRef{Type: typ, ID: id, Handle: h, CanonicalRef: canonical}, nil
}

func rowExistsByID(ctx context.Context, q queryRower, table, id string) bool {
	var one int
	return q.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE id = ?`, strings.TrimSpace(id)).Scan(&one) == nil
}

const (
	// handleSequentialAttempts keeps the historical names base, base-2, … base-8.
	handleSequentialAttempts = 8
	// Hash suffixes start at 8 hex chars and grow by 4, through 12 and beyond.
	handleHashSuffixStart = 8
	handleHashSuffixStep  = 4
	// Further digests if every length of sha256(fallbackSeed) is already taken.
	handleHashExtendRounds = 8
)

func uniqueHandleTx(ctx context.Context, q queryRower, typ, desired, fallbackSeed string) (string, error) {
	return uniqueHandleLimitTx(ctx, q, typ, desired, fallbackSeed, handles.MaxLength)
}

func uniqueHandleLimitTx(ctx context.Context, q queryRower, typ, desired, fallbackSeed string, limit int) (string, error) {
	ctx = CanonicalMaintenanceContext(ctx) // Namespace uniqueness includes inaccessible resources.

	table := resourceTables[typ]
	if table == "" {
		return "", fmt.Errorf("unknown handle resource type %q", typ)
	}
	base := handles.ShortCandidate(desired, fallbackSeed, limit)
	seen := make(map[string]struct{})
	for attempt := 0; ; attempt++ {
		candidate, ok := handleAllocationCandidateLimit(base, fallbackSeed, attempt, limit)
		if !ok {
			return "", fmt.Errorf("%w: %s", ErrHandleAllocation, typ)
		}
		if _, dup := seen[candidate]; dup {
			continue
		}
		seen[candidate] = struct{}{}
		// Sequential names stay byte-for-byte with the previous allocator.
		// Hash candidates must round-trip through Normalize so refs resolve.
		if !handles.ValidSlug(candidate) {
			continue
		}
		free, err := handleCandidateAvailable(ctx, q, table, typ, candidate)
		if err != nil {
			return "", err
		}
		if free {
			return candidate, nil
		}
	}
}

func handleAllocationCandidate(base, seed string, attempt int) (string, bool) {
	return handleAllocationCandidateLimit(base, seed, attempt, handles.MaxLength)
}

func handleAllocationCandidateLimit(base, seed string, attempt, limit int) (string, bool) {
	appendSuffix := func(suffix string) string {
		if len(suffix) > limit-1 {
			suffix = suffix[:limit-1]
		}
		cut := limit - len(suffix)
		prefix := base
		if len(prefix) > cut {
			prefix = strings.TrimRight(prefix[:cut], "-")
		}
		if prefix == "" {
			prefix = "c"
		}
		return prefix + suffix
	}
	if attempt < 0 {
		return "", false
	}
	if attempt < handleSequentialAttempts {
		if attempt == 0 {
			return base, true
		}
		return appendSuffix(fmt.Sprintf("-%d", attempt+1)), true
	}
	lengths := handleHashSuffixLengths()
	if len(lengths) == 0 {
		return "", false
	}
	hashAttempt := attempt - handleSequentialAttempts
	if hashAttempt < len(lengths) {
		return appendSuffix("-" + handleDigestHex(seed, 0)[:lengths[hashAttempt]]), true
	}
	ext := hashAttempt - len(lengths)
	if ext >= handleHashExtendRounds {
		return "", false
	}
	n := 16
	if n > lengths[len(lengths)-1] {
		n = lengths[len(lengths)-1]
	}
	return appendSuffix("-" + handleDigestHex(seed, ext+1)[:n]), true
}

func handleHashSuffixLengths() []int {
	maxHex := handles.MaxLength - 2 // one base character plus the dash
	if maxHex > sha256.Size*2 {
		maxHex = sha256.Size * 2
	}
	if maxHex < 1 {
		return nil
	}
	start := handleHashSuffixStart
	if start > maxHex {
		start = maxHex
	}
	step := handleHashSuffixStep
	if step < 1 {
		step = 1
	}
	lengths := make([]int, 0, (maxHex-start)/step+2)
	for n := start; n <= maxHex; n += step {
		lengths = append(lengths, n)
	}
	if lengths[len(lengths)-1] != maxHex {
		lengths = append(lengths, maxHex)
	}
	return lengths
}

func handleDigestHex(seed string, round int) string {
	material := seed
	if round > 0 {
		material = seed + "\x00" + strconv.Itoa(round)
	}
	sum := sha256.Sum256([]byte(material))
	return hex.EncodeToString(sum[:])
}

func appendHandleSuffix(base, suffix string) string {
	cut := handles.MaxLength - len(suffix)
	if cut < 1 {
		cut = 1
	}
	if len(base) > cut {
		return strings.TrimRight(base[:cut], "-") + suffix
	}
	return base + suffix
}

// TombstoneHandleReservationSQL seeks purged identities by kind and ref.
// EXISTS/LIMIT 1 stops at the first hit; the kind+ref index serves the collation.
const TombstoneHandleReservationSQL = `SELECT EXISTS(SELECT 1 FROM resource_access_tombstones WHERE kind=? AND ref=? COLLATE NOCASE LIMIT 1)`

// independentTombstoneHandleReservationSQL reads the projection's tombstones
// once the independent writer is installed: prepare requires the provenance
// copy to be complete and settled purges write it directly, so it holds every
// tombstone in any mode. The kind and NOCASE ref index serves the same seek.
const independentTombstoneHandleReservationSQL = `SELECT EXISTS(SELECT 1 FROM ra_private_provenance_tombstones WHERE kind=? AND ref=? COLLATE NOCASE LIMIT 1)`

// aliasHandleReservationSQL also reports, from the schema alone, whether the
// independent writer is installed, so choosing the tombstone relation adds no
// statement to an allocation.
const aliasHandleReservationSQL = `SELECT EXISTS(SELECT 1 FROM resource_handle_aliases WHERE resource_type = ? AND alias_handle = ? LIMIT 1),
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='ra_private_independent_scan_epoch')`

// reservedHandle runs the shared alias and tombstone reservation checks.
func reservedHandle(ctx context.Context, q queryRower, typ, candidate string) (bool, error) {
	var alias, independent bool
	if err := q.QueryRowContext(ctx, aliasHandleReservationSQL, typ, candidate).Scan(&alias, &independent); err != nil || alias {
		return alias, err
	}
	tombstones := TombstoneHandleReservationSQL
	if independent {
		tombstones = independentTombstoneHandleReservationSQL
	}
	return probeExists(ctx, q, tombstones, typ, candidate)
}

func handleCandidateAvailable(ctx context.Context, q queryRower, table, typ, candidate string) (bool, error) {
	checks := []struct {
		query string
		args  []any
	}{
		{`SELECT EXISTS(SELECT 1 FROM ` + table + ` WHERE handle = ? AND handle IS NOT NULL AND trim(handle) <> '' LIMIT 1)`, []any{candidate}},
		{`SELECT EXISTS(SELECT 1 FROM ` + table + ` WHERE id = ? LIMIT 1)`, []any{candidate}},
	}
	for _, check := range checks {
		taken, err := probeExists(ctx, q, check.query, check.args...)
		if err != nil {
			return false, err
		}
		if taken {
			return false, nil
		}
	}
	taken, err := reservedHandle(ctx, q, typ, candidate)
	return !taken && err == nil, err
}

func probeExists(ctx context.Context, q queryRower, query string, args ...any) (bool, error) {
	var taken int
	if err := q.QueryRowContext(ctx, query, args...).Scan(&taken); err != nil {
		return false, err
	}
	return taken != 0, nil
}

var ErrCardHandleConflict = fmt.Errorf("%w: card handle is already reserved; choose another handle", ErrConflict)

func allocateCardHandleTx(ctx context.Context, tx queryRower, requested, title, seed string) (string, error) {
	if requested == "" {
		return uniqueHandleLimitTx(ctx, tx, "card", title, seed, 40)
	}
	if !handles.ValidSlug(requested) {
		return "", invalidBoardRequest("card.handle must be a canonical lowercase slug of 1-64 characters, excluding reserved names and UUIDs")
	}
	free, err := handleCandidateAvailable(CanonicalMaintenanceContext(ctx), tx, "cards", "card", requested)
	if err != nil {
		return "", err
	}
	if !free {
		return "", ErrCardHandleConflict
	}
	return requested, nil
}
