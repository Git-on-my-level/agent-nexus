package desk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxAttachmentBytes = 4 << 20
	MaxAskAttachments  = 6
	maxCaptionRunes    = 160
)

const attachmentSchema = `
CREATE TABLE IF NOT EXISTS attachments(workspace TEXT,id TEXT,agent_id TEXT,content_type TEXT,size_bytes INTEGER,sha256 TEXT,data BLOB,created_at TEXT,PRIMARY KEY(workspace,id));
`

// AttachmentRef places an uploaded image on an ask.
type AttachmentRef struct {
	ID      string `json:"id"`
	Caption string `json:"caption,omitempty"`
	Role    string `json:"role,omitempty"`
}

type Attachment struct {
	ID          string `json:"id"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	Data        []byte `json:"-"`
}

// imageType reports the image type of data from its leading bytes, or "" for
// anything that is not a PNG, JPEG or WebP. SVG and HTML sniff as text.
func imageType(data []byte) string {
	switch kind := http.DetectContentType(data); kind {
	case "image/png":
		// A PNG must open with its header chunk, not only the signature.
		if len(data) >= 24 && bytes.Equal(data[12:16], []byte("IHDR")) {
			return kind
		}
	case "image/jpeg", "image/webp":
		return kind
	}
	return ""
}

// PutAttachment stores an image under an id derived from its bytes. A retried
// upload returns the same id, so an ask retried with the same idempotency key
// still matches its first request.
func (s *scope) PutAttachment(ctx context.Context, a Agent, data []byte) (Attachment, error) {
	if !s.agent() || a.Workspace != s.w || a.ID == "" {
		return Attachment{}, Forbidden
	}
	if len(data) > MaxAttachmentBytes {
		return Attachment{}, errTooLarge
	}
	kind := imageType(data)
	if kind == "" {
		return Attachment{}, errNotImage
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	out := Attachment{ID: "att_" + hash, ContentType: kind, Size: int64(len(data)), SHA256: hash}
	_, err := s.db.ExecContext(ctx, `INSERT INTO attachments(workspace,id,agent_id,content_type,size_bytes,sha256,data,created_at)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(workspace,id) DO NOTHING`, s.w, out.ID, a.ID, kind, out.Size, hash, data, time.Now().UTC().Format(time.RFC3339Nano))
	return out, err
}

func (s *scope) GetAttachment(ctx context.Context, w WorkspaceID, id string) (a Attachment, err error) {
	if !s.allows(w) {
		return a, Forbidden
	}
	err = s.db.QueryRowContext(ctx, "SELECT id,content_type,size_bytes,sha256,data FROM attachments WHERE workspace=? AND id=?", w, id).Scan(&a.ID, &a.ContentType, &a.Size, &a.SHA256, &a.Data)
	return
}

func attachmentProblems(refs []AttachmentRef) (out []string) {
	if len(refs) > MaxAskAttachments {
		return []string{fmt.Sprintf("attachments: at most %d per ask", MaxAskAttachments)}
	}
	for i, r := range refs {
		if strings.TrimSpace(r.ID) == "" {
			out = append(out, fmt.Sprintf("attachments[%d].id: required", i))
		}
		if utf8.RuneCountInString(r.Caption) > maxCaptionRunes {
			out = append(out, fmt.Sprintf("attachments[%d].caption: at most %d characters", i, maxCaptionRunes))
		}
		switch r.Role {
		case "", "before", "after", "screen":
		default:
			out = append(out, fmt.Sprintf("attachments[%d].role: must be one of before, after, screen", i))
		}
	}
	return
}

// extras lists what is wrong with the attachments and checklist of an ask.
func (q Ask) extras() []string {
	return append(attachmentProblems(q.Attachments), checklistProblems(q.Items)...)
}

// checkExtras runs in the transaction that stores the ask, before intake
// counts a bounce. Referenced images must be in the same workspace.
func checkExtras(tx *sql.Tx, w WorkspaceID, q Ask, tell bool) error {
	problems := q.extras()
	if tell && len(q.Attachments)+len(q.Items) > 0 {
		problems = append(problems, "attachments and items need an ask, not a tell")
	}
	if len(problems) == 0 {
		for i, r := range q.Attachments {
			var found bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM attachments WHERE workspace=? AND id=?)", w, r.ID).Scan(&found); err != nil {
				return err
			}
			if !found {
				problems = append(problems, fmt.Sprintf("attachments[%d].id: not found in this workspace", i))
			}
		}
	}
	if len(problems) > 0 {
		return &ValidationError{Details: problems}
	}
	return nil
}

func attachmentViews(w WorkspaceID, refs []AttachmentRef) []obj {
	out := []obj{}
	for _, r := range refs {
		out = append(out, obj{"id": r.ID, "caption": r.Caption, "role": r.Role, "url": "/v2/" + url.PathEscape(string(w)) + "/attachments/" + url.PathEscape(r.ID)})
	}
	return out
}
