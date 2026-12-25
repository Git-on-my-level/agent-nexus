package app

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
)

const cardListPageSize = 50
const cardListPageCap = 200

// cardPageFlags are the paging flags both card lists share.
type cardPageFlags struct {
	limit     trackedInt
	cursor    trackedString
	all, full bool
}

func (f *cardPageFlags) register(fs *flag.FlagSet) {
	fs.Var(&f.limit, "limit", "Cards to return (default 20)")
	fs.Var(&f.cursor, "cursor", "Continue from next_cursor of the previous page")
	fs.BoolVar(&f.all, "all", false, "Return every card")
	fs.BoolVar(&f.full, "full", false, "Return complete card records instead of summary rows")
}

func (f *cardPageFlags) args() (cardsListArgs, error) {
	out := cardsListArgs{limit: defaultListLimit, full: f.full}
	if f.limit.set {
		if f.all {
			return cardsListArgs{}, errnorm.Usage("invalid_flags", "use either --all or --limit")
		}
		if f.limit.value < 1 {
			return cardsListArgs{}, errnorm.Usage("invalid_flags", "--limit must be at least 1")
		}
		out.limit = f.limit.value
	}
	if f.all {
		out.limit = 0
	}
	if cursor := strings.TrimSpace(f.cursor.value); cursor != "" {
		out.query = withQueryValue(out.query, "cursor", cursor)
	}
	return out, nil
}

type cardsListArgs struct {
	board   string
	query   []queryParam
	limit   int // zero reads every card
	full    bool
	compact bool // fail when Core has no compact view
}

func parseCardsList(args []string) (cardsListArgs, error) {
	fs := newSilentFlagSet("cards list")
	var paging cardPageFlags
	paging.register(fs)
	var includeArchived, archivedOnly, includeTrashed, trashedOnly, compact bool
	var boardFlag trackedString
	var boardIDFlag trackedString
	fs.BoolVar(&compact, "compact", false, "Return stored summary and basic card fields")
	fs.Var(&boardFlag, "board", "Board ref, handle, or id; lists cards on one board")
	fs.Var(&boardIDFlag, "board-id", "Board id; equivalent to --board for scripts")
	fs.BoolVar(&includeArchived, "include-archived", false, "Include archived cards")
	fs.BoolVar(&archivedOnly, "archived-only", false, "Show only archived cards")
	fs.BoolVar(&includeTrashed, "include-trashed", false, "Include trashed cards")
	fs.BoolVar(&trashedOnly, "trashed-only", false, "Show only trashed cards")
	if err := fs.Parse(args); err != nil {
		return cardsListArgs{}, errnorm.Usage("invalid_flags", err.Error())
	}
	if err := validateLifecycleFilterFlags(includeArchived, archivedOnly, includeTrashed, trashedOnly); err != nil {
		return cardsListArgs{}, err
	}
	if len(fs.Args()) > 0 {
		return cardsListArgs{}, errnorm.Usage("invalid_args", "unexpected positional arguments for `anx cards list`")
	}
	out, err := paging.args()
	if err != nil {
		return cardsListArgs{}, err
	}
	out.compact = compact
	if out.full && compact {
		return cardsListArgs{}, errnorm.Usage("invalid_flags", "use either --full or --compact")
	}
	boardID := strings.TrimSpace(boardIDFlag.value)
	if strings.TrimSpace(boardFlag.value) != "" {
		if boardID != "" {
			return cardsListArgs{}, errnorm.Usage("invalid_flags", "`--board` and `--board-id` cannot be combined")
		}
		boardID = strings.TrimSpace(boardFlag.value)
	}
	if boardID != "" {
		if compact {
			return cardsListArgs{}, errnorm.Usage("invalid_flags", "`--compact` requires the workspace-wide card list")
		}
		if includeArchived || archivedOnly || includeTrashed || trashedOnly {
			return cardsListArgs{}, errnorm.Usage("invalid_flags", "lifecycle filters are not supported with `anx cards list --board`; use global `anx cards list` for lifecycle filtering")
		}
		out.board = boardID
		return out, nil
	}
	if err := appendLifecycleStatesForHTTPList(&out.query, "", includeArchived, archivedOnly, includeTrashed, trashedOnly); err != nil {
		return cardsListArgs{}, err
	}
	if !out.full {
		out.query = withQueryValue(out.query, "view", "compact")
	}
	return out, nil
}

// listCards runs `cards list` and `boards cards list`.
func (a *App) listCards(ctx context.Context, cfg config.Resolved, command string, args cardsListArgs) (*commandResult, error) {
	commandID, path := "cards.list", map[string]string(nil)
	if args.board != "" {
		commandID, path = "boards.cards.list", map[string]string{"board_id": args.board}
	}
	result, err := a.collectPagedCards(ctx, cfg, command, commandID, path, args.query, args.limit)
	body := commandResultBody(result)
	if err != nil || body == nil {
		return result, err
	}
	if args.compact && body["view"] != "compact" {
		return nil, errnorm.New(errnorm.KindRemote, "card_view_unsupported", "Core did not return the compact card view. Update Core to use `anx cards list --compact`.")
	}
	if !args.full {
		body["cards"] = summarizeCardRows(asSlice(body["cards"]))
	}
	return result, nil
}

// summarizeCardRows keeps what a caller needs to pick a card. The server's
// compact view already has this shape; board pages and older cores do not.
func summarizeCardRows(cards []any) []any {
	rows := make([]any, 0, len(cards))
	for _, raw := range cards {
		card := asMap(raw)
		if card == nil {
			continue
		}
		if nested := asMap(card["card"]); nested != nil {
			card = nested
		}
		row := map[string]any{"ref": firstNonEmpty(anyString(card["ref"]), resourceRef(card, "card"))}
		for _, key := range []string{"title", "column_key", "assignee_refs", "archived_at", "trashed_at"} {
			if card[key] != nil {
				row[key] = card[key]
			}
		}
		if summary := anyString(card["summary"]); summary != "" {
			row["summary"] = firstSentence(summary, 100)
		}
		rows = append(rows, row)
	}
	return rows
}

// collectPagedCards reads a card collection one bounded page at a time and
// combines the inventory into one command result. A limit above zero stops at
// that many cards and leaves next_cursor for the caller to continue.
func (a *App) collectPagedCards(ctx context.Context, cfg config.Resolved, commandName, commandID string, pathParams map[string]string, query []queryParam, limit int) (*commandResult, error) {
	compact := url.Values(queryValuesFromParams(query)).Get("view") == "compact"
	var first *commandResult
	var cards []any
	seen := map[string]struct{}{}
	resume := ""
	capped := false
	for page := 0; page < cardListPageCap; page++ {
		size := cardListPageSize
		if limit > 0 {
			size = min(size, limit-len(cards))
		}
		query = withQueryValue(query, "limit", strconv.Itoa(size))
		result, err := a.invokeTypedJSON(ctx, cfg, commandName, commandID, pathParams, query, nil)
		if err != nil {
			return result, err
		}
		body := commandResultBody(result)
		cards = append(cards, asSlice(body["cards"])...)
		cursor := strings.TrimSpace(anyString(body["next_cursor"]))
		if first == nil {
			first = result
		}
		if cursor == "" {
			resume = ""
			if page == 0 {
				if compact {
					delete(body, "next_cursor")
				}
				return result, nil
			}
			break
		}
		if _, dup := seen[cursor]; dup {
			resume = ""
			break
		}
		seen[cursor] = struct{}{}
		resume = cursor
		if limit > 0 && len(cards) >= limit {
			break
		}
		query = withQueryValue(query, "cursor", cursor)
		if page == cardListPageCap-1 {
			capped = true
		}
	}
	body := commandResultBody(first)
	if body == nil {
		return first, nil
	}
	body["cards"] = cards
	// next_cursor is only for a caller-bounded read. When the page cap is
	// reached with more pages remaining, surface list_truncated and a warning
	// instead of making the inventory look complete.
	delete(body, "next_cursor")
	if resume != "" && !capped {
		body["next_cursor"], body["truncated"] = resume, true
	}
	if capped && resume != "" {
		body["list_truncated"] = true
		first.Warnings = append(first.Warnings, output.Warning{
			Code:    "list_truncated",
			Message: fmt.Sprintf("showing %d cards; reached the %d-page limit", len(cards), cardListPageCap),
		})
	}
	status := intValue(asMap(first.Data)["status_code"])
	first.Text = formatTypedCommandText(commandID, status, headerValues(asMap(first.Data)["headers"]), body, cfg.Verbose, cfg.Headers)
	return first, nil
}

func withQueryValue(query []queryParam, name, value string) []queryParam {
	out := append([]queryParam(nil), query...)
	for i := range out {
		if out[i].name == name {
			out[i].values = []string{value}
			return out
		}
	}
	return append(out, queryParam{name: name, values: []string{value}})
}
