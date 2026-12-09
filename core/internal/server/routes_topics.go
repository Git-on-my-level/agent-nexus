package server

import (
	"net/http"
	"strings"
)

func registerTopicRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/topics", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet, http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			handleCreateTopic(w, r, opts)
		case http.MethodGet:
			handleListTopics(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST and GET are supported")
		}
	})

	registerRoute("/topics/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/topics/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		switch {
		case strings.HasSuffix(remainder, "/timeline"), strings.HasSuffix(remainder, "/workspace"):
			if r.Method == http.MethodGet {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/archive"), strings.HasSuffix(remainder, "/unarchive"), strings.HasSuffix(remainder, "/trash"), strings.HasSuffix(remainder, "/restore"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.Contains(remainder, "/"):
			return routeAccessRequirement{}
		case r.Method == http.MethodGet || r.Method == http.MethodPatch:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		remainder := strings.TrimPrefix(r.URL.Path, "/topics/")
		if remainder == "" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}

		if strings.HasSuffix(remainder, "/timeline") {
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			topicID := strings.TrimSuffix(remainder, "/timeline")
			topicID = strings.TrimSuffix(topicID, "/")
			if topicID == "" || strings.Contains(topicID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleGetTopicTimeline(w, r, opts, topicID)
			return
		}

		if strings.HasSuffix(remainder, "/workspace") {
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			topicID := strings.TrimSuffix(remainder, "/workspace")
			topicID = strings.TrimSuffix(topicID, "/")
			if topicID == "" || strings.Contains(topicID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleGetTopicWorkspace(w, r, opts, topicID)
			return
		}

		if strings.HasSuffix(remainder, "/archive") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			topicID := strings.TrimSuffix(remainder, "/archive")
			topicID = strings.TrimSuffix(topicID, "/")
			if topicID == "" || strings.Contains(topicID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleArchiveTopic(w, r, opts, topicID)
			return
		}

		if strings.HasSuffix(remainder, "/unarchive") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			topicID := strings.TrimSuffix(remainder, "/unarchive")
			topicID = strings.TrimSuffix(topicID, "/")
			if topicID == "" || strings.Contains(topicID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleUnarchiveTopic(w, r, opts, topicID)
			return
		}

		if strings.HasSuffix(remainder, "/trash") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			topicID := strings.TrimSuffix(remainder, "/trash")
			topicID = strings.TrimSuffix(topicID, "/")
			if topicID == "" || strings.Contains(topicID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleTrashTopic(w, r, opts, topicID)
			return
		}

		if strings.HasSuffix(remainder, "/restore") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			topicID := strings.TrimSuffix(remainder, "/restore")
			topicID = strings.TrimSuffix(topicID, "/")
			if topicID == "" || strings.Contains(topicID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleRestoreTopic(w, r, opts, topicID)
			return
		}

		if strings.Contains(remainder, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}

		switch r.Method {
		case http.MethodGet:
			handleGetTopic(w, r, opts, remainder)
		case http.MethodPatch:
			handlePatchTopic(w, r, opts, remainder)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and PATCH are supported")
		}
	})
}
