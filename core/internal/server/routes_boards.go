package server

import (
	"net/http"
	"strings"
)

func registerBoardRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/boards", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet, http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListBoards(w, r, opts)
		case http.MethodPost:
			handleCreateBoard(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
		}
	})

	registerRoute("/boards/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/boards/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		switch {
		case strings.HasSuffix(remainder, "/workspace"):
			if r.Method == http.MethodGet {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/archive"), strings.HasSuffix(remainder, "/unarchive"), strings.HasSuffix(remainder, "/trash"), strings.HasSuffix(remainder, "/restore"), strings.HasSuffix(remainder, "/purge"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/cards/batch"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/cards"):
			if r.Method == http.MethodGet || r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.Contains(remainder, "/cards/"):
			cardRemainder := strings.TrimSpace(strings.SplitN(remainder, "/cards/", 2)[1])
			switch {
			case strings.HasSuffix(cardRemainder, "/archive"), strings.HasSuffix(cardRemainder, "/trash"):
				if r.Method == http.MethodPost {
					return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
				}
				return routeAccessRequirement{}
			case strings.Contains(cardRemainder, "/"):
				return routeAccessRequirement{}
			case r.Method == http.MethodGet:
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			default:
				return routeAccessRequirement{}
			}
		case strings.Contains(remainder, "/"):
			return routeAccessRequirement{}
		case r.Method == http.MethodGet || r.Method == http.MethodPatch:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		remainder := strings.TrimPrefix(r.URL.Path, "/boards/")
		if remainder == "" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}

		if strings.HasSuffix(remainder, "/workspace") {
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			boardID := strings.TrimSuffix(remainder, "/workspace")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleGetBoardWorkspace(w, r, opts, boardID)
			return
		}

		if strings.HasSuffix(remainder, "/archive") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			boardID := strings.TrimSuffix(remainder, "/archive")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleArchiveBoard(w, r, opts, boardID)
			return
		}

		if strings.HasSuffix(remainder, "/unarchive") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			boardID := strings.TrimSuffix(remainder, "/unarchive")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleUnarchiveBoard(w, r, opts, boardID)
			return
		}

		if strings.HasSuffix(remainder, "/trash") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			boardID := strings.TrimSuffix(remainder, "/trash")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleTrashBoard(w, r, opts, boardID)
			return
		}

		if strings.HasSuffix(remainder, "/restore") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			boardID := strings.TrimSuffix(remainder, "/restore")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleRestoreBoard(w, r, opts, boardID)
			return
		}

		if strings.HasSuffix(remainder, "/purge") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			boardID := strings.TrimSuffix(remainder, "/purge")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handlePurgeBoard(w, r, opts, boardID)
			return
		}

		if strings.HasSuffix(remainder, "/cards/batch") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			boardID := strings.TrimSuffix(remainder, "/cards/batch")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleBatchAddBoardCards(w, r, opts, boardID)
			return
		}

		if strings.HasSuffix(remainder, "/cards") {
			boardID := strings.TrimSuffix(remainder, "/cards")
			boardID = strings.TrimSuffix(boardID, "/")
			if boardID == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			switch r.Method {
			case http.MethodGet:
				handleListBoardCards(w, r, opts, boardID)
			case http.MethodPost:
				handleAddBoardCard(w, r, opts, boardID)
			default:
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
			}
			return
		}

		if strings.Contains(remainder, "/cards/") {
			prefix, suffix, found := strings.Cut(remainder, "/cards/")
			if !found {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			boardID := strings.TrimSuffix(strings.TrimSpace(prefix), "/")
			cardRemainder := strings.TrimSpace(suffix)
			if boardID == "" || cardRemainder == "" || strings.Contains(boardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}

			if strings.HasSuffix(cardRemainder, "/archive") {
				if r.Method != http.MethodPost {
					writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
					return
				}
				cardID := strings.TrimSuffix(cardRemainder, "/archive")
				cardID = strings.TrimSuffix(cardID, "/")
				if cardID == "" || strings.Contains(cardID, "/") {
					writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
					return
				}
				handleArchiveBoardCard(w, r, opts, boardID, cardID)
				return
			}

			if strings.HasSuffix(cardRemainder, "/trash") {
				if r.Method != http.MethodPost {
					writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
					return
				}
				cardID := strings.TrimSuffix(cardRemainder, "/trash")
				cardID = strings.TrimSuffix(cardID, "/")
				if cardID == "" || strings.Contains(cardID, "/") {
					writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
					return
				}
				handleTrashBoardCard(w, r, opts, boardID, cardID)
				return
			}

			if strings.Contains(cardRemainder, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			handleGetBoardCard(w, r, opts, boardID, cardRemainder)
			return
		}

		if strings.Contains(remainder, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}

		switch r.Method {
		case http.MethodGet:
			handleGetBoard(w, r, opts, remainder)
		case http.MethodPatch:
			handleUpdateBoard(w, r, opts, remainder)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and PATCH are supported")
		}
	})
}
