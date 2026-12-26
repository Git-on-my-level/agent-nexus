package auth

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"agent-nexus-core/internal/resourceaccess"

	"github.com/google/uuid"
)

func validateEnrollment(in HostEnrollmentInput) (ed25519.PublicKey, error) {
	k, err := hostKey(in.PublicKey)
	if err != nil {
		return nil, ErrInvalidRequest
	}
	if !validSlug(in.RequestedSlug) || strings.TrimSpace(in.OSUser) == "" || len(in.OSUser) > 128 || strings.TrimSpace(in.Hostname) == "" || len(in.Hostname) > 255 || in.DiscoveredAdapters == nil || len(in.DiscoveredAdapters) > maxEnrollmentAdapters || in.Adoptions == nil || len(in.Adoptions) > maxEnrollmentAdoptions || len(in.RequestNonce) > 128 {
		return nil, ErrInvalidRequest
	}
	nonce, err := base64.RawURLEncoding.DecodeString(in.RequestNonce)
	if err != nil || len(nonce) < 16 {
		return nil, ErrInvalidRequest
	}
	seen := map[string]bool{}
	for _, n := range in.DiscoveredAdapters {
		if !validAgentName(n) || seen[n] {
			return nil, ErrInvalidRequest
		}
		seen[n] = true
	}
	seen = map[string]bool{}
	for _, a := range in.Adoptions {
		if !validAgentName(a.AgentName) || seen[a.AgentName] || a.AgentID == "" || len(a.AgentID) > 128 || a.KeyID == "" || len(a.KeyID) > 128 || a.Signature == "" || len(a.Signature) > 128 {
			return nil, ErrInvalidRequest
		}
		seen[a.AgentName] = true
	}
	return k, nil
}
func (s *Store) verifyAdoptions(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, in HostEnrollmentInput) error {
	for _, a := range in.Adoptions {
		var raw string
		var revoked, agentRevoked sql.NullString
		var kind string
		err := q.QueryRowContext(ctx, `SELECT k.public_key,k.revoked_at,p.revoked_at,`+principalKindExpr("p")+` FROM agent_keys k JOIN agents p ON p.id=k.agent_id WHERE k.id=? AND p.id=?`, a.KeyID, a.AgentID).Scan(&raw, &revoked, &agentRevoked, &kind)
		if err != nil || revoked.Valid || agentRevoked.Valid || kind != string(PrincipalKindAgent) {
			return ErrAdoptionProofInvalid
		}
		var count int
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM host_agents WHERE agent_id=?`, a.AgentID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return ErrAdoptionConflict
		}
		key, err := hostKey(raw)
		if err != nil {
			return ErrAdoptionProofInvalid
		}
		msg := "anx-host-adopt|" + in.RequestNonce + "|" + in.PublicKey + "|" + a.AgentID + "|" + a.AgentName
		if !hostSignature(key, msg, a.Signature) {
			return ErrAdoptionProofInvalid
		}
	}
	return nil
}
func expireHostEnrollmentsTx(ctx context.Context, tx Transaction) error {
	_, err := tx.ExecContext(ctx, `UPDATE host_enrollments SET status='expired' WHERE status IN ('pending','approved') AND expires_at<=?`, hostNow())
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM host_enrollments WHERE status IN ('expired','denied','completed') AND created_at<?`, time.Now().UTC().Add(-enrollmentRetention).Format(time.RFC3339Nano))
	return err
}
func (s *Store) slugAvailable(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, slug, except string) error {
	var count int
	err := q.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM hosts WHERE slug=?) + (SELECT COUNT(*) FROM host_enrollments WHERE requested_slug=? AND status='approved' AND id<>? AND expires_at>?)`, slug, slug, except, hostNow()).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrHostSlugTaken
	}
	return nil
}
func (s *Store) StartHostEnrollment(ctx context.Context, in HostEnrollmentInput, ip string) (EnrollmentStart, error) {
	if _, err := validateEnrollment(in); err != nil {
		return EnrollmentStart{}, err
	}
	tx, err := resourceaccess.NewDB(s.db).BeginTx(ctx, nil)
	if err != nil {
		return EnrollmentStart{}, err
	}
	defer tx.Rollback()
	if err := expireHostEnrollmentsTx(ctx, tx); err != nil {
		return EnrollmentStart{}, err
	}
	var workspacePending, sourcePending int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(*) FILTER (WHERE requesting_ip=?) FROM host_enrollments WHERE status='pending' AND expires_at>?`, ip, hostNow()).Scan(&workspacePending, &sourcePending); err != nil {
		return EnrollmentStart{}, err
	}
	if workspacePending >= maxPendingEnrollmentsPerWorkspace || sourcePending >= maxPendingEnrollmentsPerSource {
		return EnrollmentStart{}, ErrEnrollmentCapacity
	}
	if err := s.slugAvailable(ctx, tx, in.RequestedSlug, ""); err != nil {
		return EnrollmentStart{}, err
	}
	if err := s.verifyAdoptions(ctx, tx, in); err != nil {
		return EnrollmentStart{}, err
	}
	poll, err := hostSecret()
	if err != nil {
		return EnrollmentStart{}, err
	}
	code, err := hostUserCode()
	if err != nil {
		return EnrollmentStart{}, err
	}
	id := "henr_" + uuid.NewString()
	expires := time.Now().UTC().Add(10 * time.Minute).Format(time.RFC3339Nano)
	adapters, _ := json.Marshal(in.DiscoveredAdapters)
	adoptions, _ := json.Marshal(in.Adoptions)
	_, err = tx.ExecContext(ctx, `INSERT INTO host_enrollments(id,user_code,poll_token_hash,public_key,requested_slug,os_user,hostname,discovered_adapters_json,request_nonce,adoptions_json,requesting_ip,status,created_at,expires_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,'pending',?,?)`, id, code, tokenHash(poll), in.PublicKey, in.RequestedSlug, in.OSUser, in.Hostname, string(adapters), in.RequestNonce, string(adoptions), ip, hostNow(), expires)
	if err != nil {
		return EnrollmentStart{}, err
	}
	if err = tx.Commit(); err != nil {
		return EnrollmentStart{}, err
	}
	return EnrollmentStart{EnrollmentID: id, UserCode: code, PollToken: poll, PollIntervalSeconds: 3, ExpiresAt: expires}, nil
}
func readEnrollment(row *sql.Row, admin bool) (HostEnrollment, error) {
	var e HostEnrollment
	var adapters, adoptions, ip, code string
	err := row.Scan(&e.ID, &code, &e.RequestedSlug, &e.OSUser, &e.Hostname, &adapters, &adoptions, &ip, &e.Status, &e.ExpiresAt, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrHostNotFound
	}
	if err != nil {
		return e, err
	}
	if strings.TrimSpace(adapters) != "" {
		if err := json.Unmarshal([]byte(adapters), &e.DiscoveredAdapters); err != nil {
			return HostEnrollment{}, fmt.Errorf("decode host enrollment adapters: %w", err)
		}
	}
	var proofs []AdoptionProof
	if strings.TrimSpace(adoptions) != "" {
		if err := json.Unmarshal([]byte(adoptions), &proofs); err != nil {
			return HostEnrollment{}, fmt.Errorf("decode host enrollment adoptions: %w", err)
		}
	}
	e.AdoptionNames = []string{}
	for _, p := range proofs {
		e.AdoptionNames = append(e.AdoptionNames, p.AgentName)
	}
	if admin {
		e.UserCode = code
		e.RequestingIP = ip
	}
	if e.DiscoveredAdapters == nil {
		e.DiscoveredAdapters = []string{}
	}
	return e, nil
}

const enrollmentSelect = `SELECT id,user_code,requested_slug,os_user,hostname,discovered_adapters_json,adoptions_json,requesting_ip,status,expires_at,created_at FROM host_enrollments WHERE id=?`

func (s *Store) PollHostEnrollment(ctx context.Context, id, poll string) (HostEnrollment, error) {
	var hash string
	err := resourceaccess.NewDB(s.db).QueryRowContext(ctx, `SELECT poll_token_hash FROM host_enrollments WHERE id=?`, id).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return HostEnrollment{}, ErrHostNotFound
	}
	if err != nil {
		return HostEnrollment{}, err
	}
	if poll == "" || hash != tokenHash(poll) {
		return HostEnrollment{}, ErrInvalidToken
	}
	e, err := readEnrollment(resourceaccess.NewDB(s.db).QueryRowContext(ctx, enrollmentSelect, id), false)
	if err != nil {
		return e, err
	}
	if expired(e.ExpiresAt) && e.Status != "completed" && e.Status != "denied" {
		e.Status = "expired"
	}
	return e, nil
}
func expired(raw string) bool {
	t, e := time.Parse(time.RFC3339Nano, raw)
	return e != nil || !time.Now().UTC().Before(t)
}
func (s *Store) PendingHostEnrollments(ctx context.Context) ([]HostEnrollment, error) {
	rows, err := resourceaccess.NewDB(s.db).QueryContext(ctx, `SELECT id FROM host_enrollments WHERE status IN ('pending','approved') AND expires_at>? ORDER BY created_at`, hostNow())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	out := []HostEnrollment{}
	for _, id := range ids {
		e, err := readEnrollment(resourceaccess.NewDB(s.db).QueryRowContext(ctx, enrollmentSelect, id), true)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// PendingHostEnrollmentsPage returns a bounded page and a separately counted
// total. It reads full enrollment details only for rows in the page.
func (s *Store) PendingHostEnrollmentsPage(ctx context.Context, limit int) ([]HostEnrollment, int, error) {
	if limit < 1 {
		return nil, 0, ErrInvalidRequest
	}
	if limit > maxHostInventoryPage {
		limit = maxHostInventoryPage
	}
	now := hostNow()
	var total int
	if err := resourceaccess.NewDB(s.db).QueryRowContext(ctx, `SELECT COUNT(*) FROM host_enrollments WHERE status IN ('pending','approved') AND expires_at>?`, now).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := resourceaccess.NewDB(s.db).QueryContext(ctx, `SELECT id FROM host_enrollments WHERE status IN ('pending','approved') AND expires_at>? ORDER BY created_at,id LIMIT ?`, now, limit)
	if err != nil {
		return nil, 0, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	out := make([]HostEnrollment, 0, len(ids))
	for _, id := range ids {
		enrollment, err := readEnrollment(resourceaccess.NewDB(s.db).QueryRowContext(ctx, enrollmentSelect, id), true)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, enrollment)
	}
	return out, total, nil
}

func (s *Store) DecideHostEnrollment(ctx context.Context, id string, approve bool, admin Principal) (HostEnrollment, error) {
	tx, err := resourceaccess.NewDB(s.db).BeginTx(ctx, nil)
	if err != nil {
		return HostEnrollment{}, err
	}
	defer tx.Rollback()
	if err := requireAdministrationTx(ctx, tx, admin, false); err != nil {
		return HostEnrollment{}, err
	}
	if err := expireHostEnrollmentsTx(ctx, tx); err != nil {
		return HostEnrollment{}, err
	}
	e, err := readEnrollment(tx.QueryRowContext(ctx, enrollmentSelect, id), true)
	if err != nil {
		return e, err
	}
	if expired(e.ExpiresAt) {
		return e, ErrEnrollmentExpired
	}
	if e.Status != "pending" && (approve || e.Status != "approved") {
		return e, ErrEnrollmentConsumed
	}
	if approve {
		if err := s.slugAvailable(ctx, tx, e.RequestedSlug, id); err != nil {
			return e, err
		}
		e.Status = "approved"
	} else {
		e.Status = "denied"
	}
	_, err = tx.ExecContext(ctx, `UPDATE host_enrollments SET status=?,approved_by_actor_id=`+approverActor()+` WHERE id=? AND status IN ('pending','approved')`, e.Status, approve, admin.AgentID, admin.ActorID, id)
	if err != nil {
		return e, err
	}
	event := "host_enroll_denied"
	if approve {
		event = "host_enroll_approved"
	}
	if err = s.recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: event, ActorAgentID: admin.AgentID, ActorActorID: admin.ActorID, Metadata: map[string]any{"enrollment_id": id, "slug": e.RequestedSlug}}); err != nil {
		return e, err
	}
	return e, tx.Commit()
}
func (s *Store) CreateHostEnrollmentToken(ctx context.Context, label string, expiry time.Time, admin Principal) (HostEnrollmentToken, string, error) {
	return s.createHostEnrollmentTokenAt(ctx, label, expiry, admin, time.Now().UTC())
}
func (s *Store) CreateHostEnrollmentTokenWithTTL(ctx context.Context, label string, ttl time.Duration, admin Principal) (HostEnrollmentToken, string, error) {
	now := time.Now().UTC()
	return s.createHostEnrollmentTokenAt(ctx, label, now.Add(ttl), admin, now)
}
func (s *Store) createHostEnrollmentTokenAt(ctx context.Context, label string, expiry time.Time, admin Principal, now time.Time) (HostEnrollmentToken, string, error) {
	if strings.TrimSpace(label) == "" || len(label) > 120 || expiry.Before(now.Add(10*time.Minute)) || expiry.After(now.Add(24*time.Hour)) {
		return HostEnrollmentToken{}, "", ErrInvalidRequest
	}
	secret, err := hostSecret()
	if err != nil {
		return HostEnrollmentToken{}, "", err
	}
	t := HostEnrollmentToken{ID: "htok_" + uuid.NewString(), Label: label, CreatedAt: now.Format(time.RFC3339Nano), ExpiresAt: expiry.UTC().Format(time.RFC3339Nano)}
	tx, err := resourceaccess.NewDB(s.db).BeginTx(ctx, nil)
	if err != nil {
		return HostEnrollmentToken{}, "", err
	}
	defer tx.Rollback()
	if err := requireAdministrationTx(ctx, tx, admin, false); err != nil {
		return HostEnrollmentToken{}, "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO host_enrollment_tokens(id,label,token_hash,created_at,expires_at,created_by_agent_id) VALUES(?,?,?,?,?,?)`, t.ID, t.Label, tokenHash(secret), t.CreatedAt, t.ExpiresAt, admin.AgentID)
	if err != nil {
		return HostEnrollmentToken{}, "", err
	}
	if err = s.recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: "host_enrollment_token_created", ActorAgentID: admin.AgentID, ActorActorID: admin.ActorID, Metadata: map[string]any{"token_id": t.ID, "label": t.Label, "expires_at": t.ExpiresAt}}); err != nil {
		return HostEnrollmentToken{}, "", err
	}
	return t, secret, tx.Commit()
}
func (s *Store) ListHostEnrollmentTokens(ctx context.Context) ([]HostEnrollmentToken, error) {
	rows, err := resourceaccess.NewDB(s.db).QueryContext(ctx, `SELECT id,label,created_at,expires_at,consumed_at,revoked_at FROM host_enrollment_tokens ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HostEnrollmentToken{}
	for rows.Next() {
		var t HostEnrollmentToken
		var c, r sql.NullString
		if err := rows.Scan(&t.ID, &t.Label, &t.CreatedAt, &t.ExpiresAt, &c, &r); err != nil {
			return nil, err
		}
		if c.Valid {
			t.ConsumedAt = &c.String
		}
		if r.Valid {
			t.RevokedAt = &r.String
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Store) RevokeHostEnrollmentToken(ctx context.Context, id string, admin Principal) (HostEnrollmentToken, error) {
	tx, err := resourceaccess.NewDB(s.db).BeginTx(ctx, nil)
	if err != nil {
		return HostEnrollmentToken{}, err
	}
	defer tx.Rollback()
	if err := requireAdministrationTx(ctx, tx, admin, false); err != nil {
		return HostEnrollmentToken{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE host_enrollment_tokens SET revoked_at=? WHERE id=? AND consumed_at IS NULL AND revoked_at IS NULL`, hostNow(), id)
	if err != nil {
		return HostEnrollmentToken{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return HostEnrollmentToken{}, ErrHostNotFound
	}
	if err = s.recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: "host_enrollment_token_revoked", ActorAgentID: admin.AgentID, ActorActorID: admin.ActorID, Metadata: map[string]any{"token_id": id}}); err != nil {
		return HostEnrollmentToken{}, err
	}
	if err = tx.Commit(); err != nil {
		return HostEnrollmentToken{}, err
	}
	items, err := s.ListHostEnrollmentTokens(ctx)
	if err != nil {
		return HostEnrollmentToken{}, err
	}
	for _, t := range items {
		if t.ID == id {
			return t, err
		}
	}
	return HostEnrollmentToken{}, ErrHostNotFound
}
func (s *Store) CompleteHostEnrollment(ctx context.Context, id, poll, signature string) (Host, error) {
	tx, err := resourceaccess.NewDB(s.db).BeginTx(ctx, nil)
	if err != nil {
		return Host{}, err
	}
	defer tx.Rollback()
	var in HostEnrollmentInput
	var hash, status, expiry, adapters, adoptions string
	err = tx.QueryRowContext(ctx, `SELECT poll_token_hash,public_key,requested_slug,os_user,hostname,discovered_adapters_json,request_nonce,adoptions_json,status,expires_at FROM host_enrollments WHERE id=?`, id).Scan(&hash, &in.PublicKey, &in.RequestedSlug, &in.OSUser, &in.Hostname, &adapters, &in.RequestNonce, &adoptions, &status, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return Host{}, ErrHostNotFound
	}
	if err != nil {
		return Host{}, err
	}
	if poll == "" || hash != tokenHash(poll) {
		return Host{}, ErrInvalidToken
	}
	if expired(expiry) {
		return Host{}, ErrEnrollmentExpired
	}
	if status == "pending" {
		return Host{}, ErrEnrollmentPending
	}
	if status == "denied" {
		return Host{}, ErrEnrollmentDenied
	}
	if status != "approved" {
		return Host{}, ErrEnrollmentConsumed
	}
	json.Unmarshal([]byte(adapters), &in.DiscoveredAdapters)
	json.Unmarshal([]byte(adoptions), &in.Adoptions)
	key, err := hostKey(in.PublicKey)
	if err != nil {
		return Host{}, err
	}
	if !hostSignature(key, "anx-host-enroll-complete|"+id+"|"+poll, signature) {
		return Host{}, ErrKeyMismatch
	}
	h, err := s.createHostTx(ctx, tx, in, id, true)
	if err != nil {
		return Host{}, err
	}
	err = completeEnrollmentTx(ctx, tx, id, h.ID)
	if err != nil {
		return Host{}, err
	}
	if err = tx.Commit(); err != nil {
		return Host{}, err
	}
	return s.GetHost(ctx, h.ID)
}
func (s *Store) CompleteHeadlessHostEnrollment(ctx context.Context, in HostEnrollmentInput) (Host, error) {
	key, err := validateEnrollment(in)
	if err != nil {
		return Host{}, err
	}
	if !hostSignature(key, "anx-host-headless-enroll|"+in.RequestNonce+"|"+in.RequestedSlug+"|"+in.PublicKey, in.Signature) {
		return Host{}, ErrKeyMismatch
	}
	tx, err := resourceaccess.NewDB(s.db).BeginTx(ctx, nil)
	if err != nil {
		return Host{}, err
	}
	defer tx.Rollback()
	if err := expireHostEnrollmentsTx(ctx, tx); err != nil {
		return Host{}, err
	}
	var id, expiry, creatorID, creatorActorID string
	var consumed, revoked sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT t.id,t.expires_at,t.consumed_at,t.revoked_at,t.created_by_agent_id,COALESCE(a.actor_id,'') FROM host_enrollment_tokens t LEFT JOIN agents a ON a.id=t.created_by_agent_id WHERE t.token_hash=?`, tokenHash(in.EnrollmentToken)).Scan(&id, &expiry, &consumed, &revoked, &creatorID, &creatorActorID)
	if err != nil || consumed.Valid || revoked.Valid || expired(expiry) {
		return Host{}, ErrInvalidToken
	}
	h, err := s.createHostTx(ctx, tx, in, "", false)
	if err != nil {
		return Host{}, err
	}
	err = consumeEnrollmentTokenTx(ctx, tx, id, h.ID)
	if err != nil {
		return Host{}, err
	}
	if err = s.recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: "host_enrollment_token_consumed", Metadata: map[string]any{"token_id": id, "host_id": h.ID, "host_key_id": h.KeyID, "slug": in.RequestedSlug, "issuer_principal_id": creatorID, "issuer_actor_id": creatorActorID}}); err != nil {
		return Host{}, err
	}
	if err = tx.Commit(); err != nil {
		return Host{}, err
	}
	return s.GetHost(ctx, h.ID)
}
func (s *Store) createHostTx(ctx context.Context, tx Transaction, in HostEnrollmentInput, except string, frozenProofs bool) (Host, error) {
	if err := s.slugAvailable(ctx, tx, in.RequestedSlug, except); err != nil {
		return Host{}, err
	}
	if !frozenProofs {
		if err := s.verifyAdoptions(ctx, tx, in); err != nil {
			return Host{}, err
		}
	} else {
		for _, proof := range in.Adoptions {
			var revoked sql.NullString
			if err := tx.QueryRowContext(ctx, `SELECT revoked_at FROM agents WHERE id=? AND NOT EXISTS(SELECT 1 FROM host_agents WHERE agent_id=?)`, proof.AgentID, proof.AgentID).Scan(&revoked); err != nil || revoked.Valid {
				return Host{}, ErrAdoptionConflict
			}
		}
	}
	id := "host_" + uuid.NewString()
	keyID := "hkey_" + uuid.NewString()
	now := hostNow()
	adapters, _ := json.Marshal(in.DiscoveredAdapters)
	_, err := tx.ExecContext(ctx, `INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES(?,?,?,?,?,?,?)`, id, in.RequestedSlug, in.RequestedSlug, in.OSUser, in.Hostname, string(adapters), now)
	if err != nil {
		return Host{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO host_keys(id,host_id,public_key,created_at) VALUES(?,?,?,?)`, keyID, id, in.PublicKey, now)
	if err != nil {
		return Host{}, err
	}
	for _, a := range in.Adoptions {
		handle := a.AgentName + "." + in.RequestedSlug
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM agents WHERE username=? AND id<>?`, handle, a.AgentID).Scan(&count); err != nil {
			return Host{}, err
		}
		if count > 0 {
			return Host{}, ErrAgentHandleTaken
		}
		res, err := tx.ExecContext(ctx, `UPDATE agents SET username=?,updated_at=?,metadata_json=json_set(metadata_json,'$.auth_admin',false,'$.grants',json('[]'),'$.auth_method','host_assertion') WHERE id=? AND revoked_at IS NULL`, handle, now, a.AgentID)
		if err != nil {
			return Host{}, err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return Host{}, ErrAdoptionConflict
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES(?,?,?,'adopted')`, id, a.AgentName, a.AgentID)
		if err != nil {
			return Host{}, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE agent_keys SET revoked_at=? WHERE agent_id=? AND revoked_at IS NULL`, now, a.AgentID)
		if err != nil {
			return Host{}, err
		}
		if err := revokeChildSessions(ctx, tx, a.AgentID, now); err != nil {
			return Host{}, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE actors SET display_name=? WHERE id=(SELECT actor_id FROM agents WHERE id=?)`, a.AgentName+" on "+in.RequestedSlug, a.AgentID)
		if err != nil {
			return Host{}, err
		}
		if err = s.recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: "host_agent_adopted", SubjectAgentID: a.AgentID, Metadata: map[string]any{"host_id": id, "name": a.AgentName}}); err != nil {
			return Host{}, err
		}
	}
	if err = s.recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: "host_enroll_completed", Metadata: map[string]any{"host_id": id, "slug": in.RequestedSlug}}); err != nil {
		return Host{}, err
	}
	return Host{ID: id, KeyID: keyID}, nil
}
