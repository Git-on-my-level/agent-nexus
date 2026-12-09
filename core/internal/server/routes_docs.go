package server

import (
	"net/http"
	"strings"
)

func registerDocRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/reports/preview", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/reports/preview" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		handlePreviewReport(w, r, opts)
	})

	registerRoute("/docs", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet, http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListDocuments(w, r, opts)
		case http.MethodPost:
			handleCreateDocument(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
		}
	})

	registerRoute("/docs/search", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleSearchDocuments(w, r, opts)
	})

	registerRoute("/docs/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/docs/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		switch {
		case strings.HasSuffix(remainder, "/purge"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/restore"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/archive"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/unarchive"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/trash"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/report"):
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: r.Method == http.MethodGet}
		case strings.HasSuffix(remainder, "/history"):
			if r.Method == http.MethodGet {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/revisions"):
			if r.Method == http.MethodGet || r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.Contains(remainder, "/revisions/"):
			if r.Method == http.MethodGet {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/comments"):
			if r.Method == http.MethodGet || r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/replies") && strings.Contains(remainder, "/comments/"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.Contains(remainder, "/comments/"):
			if r.Method == http.MethodPatch || r.Method == http.MethodDelete {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.Contains(remainder, "/"):
			return routeAccessRequirement{}
		case r.Method == http.MethodGet, r.Method == http.MethodPatch, r.Method == http.MethodPut:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		remainder := strings.TrimPrefix(r.URL.Path, "/docs/")
		if remainder == "" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}

		if strings.HasSuffix(remainder, "/report") {
			documentID := strings.TrimSuffix(remainder, "/report")
			if r.Method != http.MethodGet {
				writeError(w, 405, "method_not_allowed", "only GET is supported")
				return
			}
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, 404, "not_found", "endpoint not found")
				return
			}
			handleRenderReport(w, r, opts, documentID)
			return
		}

		if strings.HasSuffix(remainder, "/purge") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			documentID := strings.TrimSuffix(remainder, "/purge")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handlePurgeDocument(w, r, opts, documentID)
			return
		}

		if strings.HasSuffix(remainder, "/restore") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			documentID := strings.TrimSuffix(remainder, "/restore")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleRestoreDocument(w, r, opts, documentID)
			return
		}

		if strings.HasSuffix(remainder, "/archive") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			documentID := strings.TrimSuffix(remainder, "/archive")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleArchiveDocument(w, r, opts, documentID)
			return
		}

		if strings.HasSuffix(remainder, "/unarchive") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			documentID := strings.TrimSuffix(remainder, "/unarchive")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleUnarchiveDocument(w, r, opts, documentID)
			return
		}

		if strings.HasSuffix(remainder, "/trash") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			documentID := strings.TrimSuffix(remainder, "/trash")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleTrashDocument(w, r, opts, documentID)
			return
		}

		if strings.HasSuffix(remainder, "/history") {
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			documentID := strings.TrimSuffix(remainder, "/history")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleListDocumentHistory(w, r, opts, documentID)
			return
		}

		if strings.HasSuffix(remainder, "/revisions") {
			documentID := strings.TrimSuffix(remainder, "/revisions")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			switch r.Method {
			case http.MethodGet:
				handleListDocumentHistory(w, r, opts, documentID)
			case http.MethodPost:
				handleCreateDocumentRevision(w, r, opts, documentID)
			default:
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
			}
			return
		}

		revisionSuffix := "/revisions/"
		if idx := strings.Index(remainder, revisionSuffix); idx > 0 {
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			documentID := strings.TrimSpace(remainder[:idx])
			revisionID := strings.TrimSpace(remainder[idx+len(revisionSuffix):])
			if documentID == "" || revisionID == "" || strings.Contains(documentID, "/") || strings.Contains(revisionID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleGetDocumentRevision(w, r, opts, documentID, revisionID)
			return
		}

		if strings.HasSuffix(remainder, "/comments") {
			documentID := strings.TrimSuffix(remainder, "/comments")
			documentID = strings.TrimSuffix(documentID, "/")
			if documentID == "" || strings.Contains(documentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			switch r.Method {
			case http.MethodGet:
				handleListDocumentComments(w, r, opts, documentID)
			case http.MethodPost:
				handleCreateDocumentComment(w, r, opts, documentID, "")
			default:
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
			}
			return
		}

		if strings.HasSuffix(remainder, "/replies") {
			without := strings.TrimSuffix(remainder, "/replies")
			without = strings.TrimSuffix(without, "/")
			idx := strings.Index(without, "/comments/")
			if idx <= 0 {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			documentID := strings.TrimSpace(without[:idx])
			commentID := strings.TrimSpace(without[idx+len("/comments/"):])
			if documentID == "" || commentID == "" || strings.Contains(documentID, "/") || strings.Contains(commentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			handleCreateDocumentComment(w, r, opts, documentID, commentID)
			return
		}

		if idx := strings.Index(remainder, "/comments/"); idx > 0 {
			documentID := strings.TrimSpace(remainder[:idx])
			commentID := strings.TrimSpace(remainder[idx+len("/comments/"):])
			if documentID == "" || commentID == "" || strings.Contains(documentID, "/") || strings.Contains(commentID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			switch r.Method {
			case http.MethodPatch:
				handleUpdateDocumentComment(w, r, opts, documentID, commentID)
			case http.MethodDelete:
				handleDeleteDocumentComment(w, r, opts, documentID, commentID)
			default:
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only PATCH and DELETE are supported")
			}
			return
		}

		if strings.Contains(remainder, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}

		switch r.Method {
		case http.MethodGet:
			handleGetDocument(w, r, opts, remainder)
		case http.MethodPatch:
			handlePatchDocument(w, r, opts, remainder)
		case http.MethodPut:
			handlePutDocument(w, r, opts, remainder)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET, PATCH, and PUT are supported")
		}
	})
}
