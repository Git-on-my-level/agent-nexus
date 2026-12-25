// Default bounds for list reads. Every list prints at most defaultListLimit
// rows unless the caller passes --limit or --all.

package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"agent-nexus-cli/internal/errnorm"
)

const defaultListLimit = 20

type listBound struct {
	flag   string // the command's own limit flag; empty when the CLI cuts the result
	all    bool   // --all is supported: the read is complete without a limit
	stored string // a second spelling of flag that also counts as a caller's limit
}

var boundedLists = map[string]listBound{
	// The server returns everything when no limit is sent.
	"topics list":  {flag: "limit", all: true},
	"boards list":  {flag: "limit", all: true},
	"docs list":    {flag: "limit", all: true},
	"actors list":  {flag: "limit", all: true},
	"threads list": {flag: "limit", all: true},
	"events list":  {flag: "max-events", stored: "max", all: true},
	// The server has its own larger page; next_cursor continues.
	"work list":            {flag: "limit"},
	"docs search":          {flag: "limit"},
	"cards history":        {flag: "limit"},
	"runs list":            {flag: "limit"},
	"auth principals list": {flag: "limit"},
	"auth audit list":      {flag: "limit"},
	// The route has no limit, so the CLI cuts the rows and reports the total.
	"artifacts list":     {all: true},
	"ref-edges list":     {all: true},
	"secret list":        {all: true},
	"auth invites list":  {all: true},
	"series list":        {all: true},
	"adapters list":      {all: true},
	"notifications list": {all: true},
}

// clientBound cuts a result the server could not bound. Zero means no cut.
type clientBound int

// applyListBounds rewrites --limit, --all and the default into flags the
// command already understands, before usage checks run.
func applyListBounds(args []string) ([]string, clientBound, error) {
	bound, start, ok := matchBoundedList(args)
	if !ok {
		return args, 0, nil
	}
	protected := globalScanValueTokens(args)
	out := append([]string{}, args[:start]...)
	all, limit, own := false, "", false
	for i := start; i < len(args); i++ {
		name, value, inline, isFlag := parseLongOptionToken(args[i])
		if args[i] == "--" {
			out = append(out, args[i:]...)
			break
		}
		if protected[i] || !isFlag {
			out = append(out, args[i])
			continue
		}
		switch {
		case name == "all" && bound.all:
			all = true
			if inline {
				parsed, err := strconvParseBool(value)
				if err != nil {
					return args, 0, errnorm.Usage("invalid_flags", "invalid value for --all: "+err.Error())
				}
				all = parsed
			}
		case name == "limit" && bound.flag != "limit":
			if !inline {
				if i+1 >= len(args) {
					return args, 0, errnorm.Usage("invalid_flags", "flag needs an argument: --limit")
				}
				i++
				value = args[i]
			}
			if n, err := strconv.Atoi(value); err != nil || n < 1 {
				return args, 0, errnorm.Usage("invalid_flags", fmt.Sprintf("--limit must be a positive number, not %q", value))
			}
			limit = value
		default:
			own = own || name == bound.flag || (bound.stored != "" && name == bound.stored)
			out = append(out, args[i])
		}
	}
	if all {
		if limit != "" || own {
			return args, 0, errnorm.Usage("invalid_flags", "use either --all or --limit")
		}
		return out, 0, nil
	}
	if own {
		return out, 0, nil
	}
	if limit == "" {
		limit = strconv.Itoa(defaultListLimit)
	}
	if bound.flag == "" {
		n, _ := strconv.Atoi(limit)
		return out, clientBound(n), nil
	}
	// Flags go right after the command path, ahead of any positional.
	flags := append([]string{"--" + bound.flag, limit}, out[start:]...)
	return append(out[:start:start], flags...), 0, nil
}

func matchBoundedList(args []string) (listBound, int, bool) {
	offset := 0
	if len(args) > 0 && args[0] == "debug" {
		offset = 1
	}
	for width := min(3, len(args)-offset); width >= 2; width-- {
		path := append([]string{}, args[offset:offset+width]...)
		if path[width-1] == "ls" {
			path[width-1] = "list"
		}
		if bound, ok := boundedLists[strings.Join(path, " ")]; ok {
			return bound, offset + width, true
		}
	}
	return listBound{}, 0, false
}

// apply cuts each top-level row list and reports what was left out. The text
// view has one heading line and one line per row.
func (limit clientBound) apply(value any, text string) (any, string) {
	if limit <= 0 {
		return value, text
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return value, text
	}
	var root map[string]any
	if json.Unmarshal(encoded, &root) != nil {
		return value, text
	}
	total := 0
	for key, raw := range root {
		if rows, ok := raw.([]any); ok && len(rows) > int(limit) {
			root[key] = rows[:limit]
			total = max(total, len(rows))
		}
	}
	if total == 0 {
		return value, text
	}
	root["total"], root["truncated"] = total, true
	if lines := strings.Split(strings.TrimRight(text, "\n"), "\n"); len(lines) == total+1 {
		text = strings.Join(lines[:int(limit)+1], "\n") + fmt.Sprintf("\n%d of %d shown; use --all or --limit", int(limit), total)
	}
	return root, text
}

// writesOutputFile lists commands whose own --output names a file.
func writesOutputFile(args []string) bool {
	if len(args) < 2 {
		return false
	}
	switch args[0] + " " + args[1] {
	case "artifacts content", "artifacts download", "report preview":
		return true
	}
	return false
}
