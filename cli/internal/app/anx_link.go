package app

import (
	"fmt"
	"net/url"
	"strings"

	"agent-nexus-cli/internal/errnorm"
)

// ParseANXLink interprets a browser or API URL, or a typed ref. It never
// follows a link. Origin and the workspace slugs are selectors, not an API base.
func ParseANXLink(raw string) (resourceLocator, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") && !strings.HasPrefix(raw, "/") {
		return linkRef(raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return resourceLocator{}, errnorm.Usage("invalid_request", "invalid ANX URL")
	}
	var loc resourceLocator
	if (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" {
		loc.Origin = u.Scheme + "://" + u.Host
	} else if !strings.HasPrefix(raw, "/inbox?") {
		return resourceLocator{}, invalidLink()
	}
	// Split before unescaping: an encoded slash must never change the route.
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	for i, part := range parts {
		parts[i], err = url.PathUnescape(part)
		if err != nil || parts[i] == "" || parts[i] == "." || parts[i] == ".." {
			return resourceLocator{}, invalidLink()
		}
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return resourceLocator{}, invalidLink()
	}
	if len(parts) == 2 && parts[0] == "hosted" && parts[1] == "inbox" {
		workspace, id, ok := strings.Cut(query.Get("thread"), "|")
		org, ws, slash := strings.Cut(workspace, "/")
		if !ok || !slash || len(query["thread"]) != 1 || !linkSegment(org) || !linkSegment(ws) {
			return resourceLocator{}, invalidLink()
		}
		loc.OrgSlug, loc.WorkspaceSlug = org, ws
		return loc.inboxThread(id)
	}

	for i, part := range parts[:len(parts)-1] {
		switch part {
		case "ws":
			if i+3 >= len(parts) {
				return resourceLocator{}, invalidLink()
			}
			loc.OrgSlug, loc.WorkspaceSlug = parts[i+1], parts[i+2]
			parts = parts[i+3:]
		case "o":
			if i+4 >= len(parts) || parts[i+2] != "w" {
				return resourceLocator{}, invalidLink()
			}
			loc.OrgSlug, loc.WorkspaceSlug = parts[i+1], parts[i+3]
			parts = parts[i+4:]
		default:
			continue
		}
		if !linkSegment(loc.OrgSlug) || !linkSegment(loc.WorkspaceSlug) {
			return resourceLocator{}, invalidLink()
		}
		break
	}
	if len(parts) == 1 && parts[0] == "inbox" && len(query["thread"]) == 1 {
		return loc.inboxThread(query.Get("thread"))
	}
	if len(parts) >= 2 && parts[0] == "inbox" && parts[1] == "threads" {
		if len(parts) != 3 {
			return resourceLocator{}, invalidLink()
		}
		return loc.inboxThread(parts[2])
	}
	if len(parts) == 1 && parts[0] == "initiatives" && query.Get("project_ref") != "" {
		parts = []string{"r", query.Get("project_ref")}
	}
	if len(parts) == 1 && parts[0] == "events" {
		parts = append(parts, eventIDFromFragment(u.Fragment))
	}
	if len(parts) < 2 {
		return resourceLocator{}, invalidLink()
	}
	// Self-hosted web roots can have a path prefix.
	if loc.WorkspaceSlug == "" && len(parts) > 3 && parts[len(parts)-3] == "docs" && (parts[len(parts)-2] == "revisions" || parts[len(parts)-1] == "edit") {
		parts = parts[len(parts)-3:]
	} else if loc.WorkspaceSlug == "" && len(parts) > 2 && !(len(parts) == 3 && parts[0] == "docs" && (parts[1] == "revisions" || parts[2] == "edit")) {
		parts = parts[len(parts)-2:]
	}
	if len(parts) == 3 && parts[0] == "docs" {
		if parts[1] == "revisions" {
			if !linkSegment(parts[2]) {
				return resourceLocator{}, invalidLink()
			}
			loc.Kind, loc.ID, loc.Ref = "document_revision", parts[2], "document_revision:"+parts[2]
			return loc, nil
		}
		if parts[2] == "edit" {
			parts = parts[:2]
		}
	}
	if len(parts) != 2 {
		return resourceLocator{}, invalidLink()
	}
	route, id := parts[0], parts[1]
	if route == "inbox" {
		return loc.inboxThread(id)
	}
	if route == "r" {
		ref, err := linkRef(id)
		if err != nil {
			return resourceLocator{}, err
		}
		ref.Origin, ref.OrgSlug, ref.WorkspaceSlug = loc.Origin, loc.OrgSlug, loc.WorkspaceSlug
		return ref, nil
	}
	if !linkSegment(id) {
		return resourceLocator{}, invalidLink()
	}
	loc.ID = id
	switch route {
	case "boards":
		loc.Kind = "board"
		if query.Has("card") {
			if len(query["card"]) != 1 || !linkSegment(query.Get("card")) {
				return resourceLocator{}, invalidLink()
			}
			loc.Kind, loc.BoardID, loc.ID = "card", id, query.Get("card")
		}
	case "topics", "docs":
		loc.Kind, loc.EventID = canonicalResourceKind(route), eventIDFromFragment(u.Fragment)
		if route == "docs" && query.Has("revision") {
			loc.RevisionID = query.Get("revision")
			if len(query["revision"]) != 1 || !linkSegment(loc.RevisionID) {
				return resourceLocator{}, invalidLink()
			}
		}
	case "initiatives", "cards", "work":
		loc.Kind, loc.ID = "card", strings.TrimPrefix(id, "card:")
	case "agents":
		loc.Kind, loc.ID = "actor", strings.TrimPrefix(id, "actor:")
	case "artifacts", "threads":
		loc.Kind = canonicalResourceKind(route)
	case "events":
		loc.Kind = "event"
	default:
		return resourceLocator{}, invalidLink()
	}
	if !linkSegment(loc.ID) {
		return resourceLocator{}, invalidLink()
	}
	return loc, nil
}

func invalidLink() error {
	return errnorm.Usage("invalid_request", "expected an ANX resource URL or Inbox link with a thread id")
}

func linkSegment(s string) bool {
	return s != "" && strings.Trim(s, ".") != "" && !strings.ContainsAny(s, "/\\|?#% \t\r\n\x00")
}

func linkRefValue(s string) bool {
	return s != "" && strings.Trim(s, ".") != "" && !strings.ContainsAny(s, "\r\n\x00")
}

func (loc resourceLocator) inboxThread(id string) (resourceLocator, error) {
	loc.Kind, loc.ID = "inbox_thread", strings.TrimPrefix(stripThreadRef(id), "event:")
	if !linkSegment(loc.ID) {
		return resourceLocator{}, invalidLink()
	}
	return loc, nil
}

func linkRef(raw string) (resourceLocator, error) {
	kind, value, ref, err := parseTypedRef(raw)
	if err != nil {
		return resourceLocator{}, errnorm.Usage("invalid_request", "`anx read` requires an ANX URL or typed ref such as card:launch or thread:launch")
	}
	kind = canonicalResourceKind(kind)
	switch kind {
	case "agent":
		kind = "actor"
	case "series":
		return resourceLocator{Kind: kind, ID: value, Ref: ref}, nil
	case "board", "card", "topic", "document", "artifact", "thread", "event", "actor", "ruling", "document_revision", "card_revision", "host", "run", "inbox":
	default:
		return resourceLocator{}, errnorm.Usage("invalid_request", fmt.Sprintf("unsupported resource ref kind %q for `anx read`", kind))
	}
	if !linkRefValue(value) {
		return resourceLocator{}, invalidLink()
	}
	return resourceLocator{Kind: kind, ID: value, Ref: ref}, nil
}
