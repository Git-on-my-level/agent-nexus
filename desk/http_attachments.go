package desk

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
)

var (
	errTooLarge = errors.New("attachment exceeds 4 MiB")
	errNotImage = errors.New("only PNG, JPEG and WebP images are accepted")
)

// Room for multipart boundaries and part headers around one image.
const multipartOverhead = 64 << 10

func (h api) routeAttachments(m *http.ServeMux) {
	m.HandleFunc("POST /v2/{workspace}/attachments", h.attachments)
	m.HandleFunc("GET /v2/{workspace}/attachments/{id}", h.attachments)
}

func (h api) attachments(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	p, err := h.Principal(r)
	if err != nil {
		attachmentJSON(w, 401, obj{"error": "unauthorized"})
		return
	}
	ws := WorkspaceID(r.PathValue("workspace"))
	var s Scope
	var agent Agent
	switch x := p.(type) {
	case Agent:
		if x.ID != "" && ws != "" && x.Workspace == ws {
			s, agent = h.In(ws), x
		}
	case Human:
		if x.ID != "" && x.allows(ws) && r.Method != "POST" {
			s = h.ForHuman(x.ID, []WorkspaceID{ws})
		}
	}
	if s == nil {
		attachmentError(w, Forbidden)
		return
	}
	if r.Method == "POST" {
		data, err := readImage(w, r)
		if err != nil {
			attachmentError(w, err)
			return
		}
		out, err := s.PutAttachment(r.Context(), agent, data)
		if err != nil {
			attachmentError(w, err)
			return
		}
		attachmentJSON(w, 201, out)
		return
	}
	a, err := s.GetAttachment(r.Context(), ws, r.PathValue("id"))
	if err != nil {
		attachmentError(w, err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", a.ContentType)
	header.Set("Content-Length", strconv.Itoa(len(a.Data)))
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	header.Set("Cache-Control", "private, max-age=86400, immutable")
	// A browser cache must not serve one principal's image to the next.
	header.Set("Vary", "Authorization, Cookie")
	w.Write(a.Data)
}

// readImage accepts raw bytes under an image Content-Type, or the multipart
// field "file". A declared image type must match the bytes.
func readImage(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	declared, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return nil, errNotImage
	}
	var body io.Reader
	if declared == "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, MaxAttachmentBytes+multipartOverhead)
		parts, err := r.MultipartReader()
		if err != nil {
			return nil, Invalid
		}
		for body == nil {
			part, err := parts.NextPart()
			if err != nil {
				return nil, readError(err)
			}
			if part.FormName() != "file" {
				continue
			}
			body = part
			declared, _, _ = mime.ParseMediaType(part.Header.Get("Content-Type"))
			if declared == "application/octet-stream" {
				declared = ""
			}
		}
	} else {
		if declared != "image/png" && declared != "image/jpeg" && declared != "image/webp" {
			return nil, errNotImage
		}
		r.Body = http.MaxBytesReader(w, r.Body, MaxAttachmentBytes+1)
		body = r.Body
	}
	data, err := io.ReadAll(io.LimitReader(body, MaxAttachmentBytes+1))
	if err != nil {
		return nil, readError(err)
	}
	if len(data) > MaxAttachmentBytes {
		return nil, errTooLarge
	}
	if kind := imageType(data); kind == "" || declared != "" && declared != kind {
		return nil, errNotImage
	}
	return data, nil
}

func readError(err error) error {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return errTooLarge
	}
	return Invalid
}

func attachmentError(w http.ResponseWriter, err error) {
	code, message := 500, ""
	switch {
	case errors.Is(err, errNotImage):
		code, message = 415, err.Error()
	case errors.Is(err, errTooLarge):
		code, message = 413, err.Error()
	case errors.Is(err, sql.ErrNoRows):
		code = 404
	case errors.Is(err, Forbidden):
		code = 403
	case errors.Is(err, Invalid):
		code = 400
	}
	body := obj{"error": http.StatusText(code)}
	if message != "" {
		body["details"] = []string{message}
	}
	attachmentJSON(w, code, body)
}

func attachmentJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
