// Output mode selection (JSON by default, --text on request) and the single
// error line every failed command prints on stderr.

package app

import (
	"fmt"
	"os"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
)

// explicitJSON reports that the caller asked for JSON rather than getting it
// by default.
func explicitJSON(cfg config.Resolved) bool { return cfg.JSON && cfg.Sources["json"] != "default" }

// jsonOutput resolves the output mode before config is loaded, for errors that
// can happen first. JSON is the default; --text or ANX_JSON=false selects text.
func (a *App) jsonOutput(overrides config.Overrides) bool {
	if overrides.JSON != nil {
		return *overrides.JSON
	}
	if a.Getenv != nil {
		if value, err := strconvParseBool(a.Getenv("ANX_JSON")); err == nil {
			return value
		}
	}
	return true
}

// isDocumentResult reports results whose text is the product: help, guides and
// bundled reference pages.
func isDocumentResult(command string, result *commandResult) bool {
	if result.Data == nil {
		return true
	}
	if data, ok := result.Data.(map[string]any); ok && anyString(data["help_text"]) != "" {
		return true
	}
	switch strings.TrimPrefix(command, "debug ") {
	case "concepts", "primitives guide", "meta docs", "meta doc", "meta skill":
		return true
	}
	return false
}

// bareOutput returns the whole output of a document or single-value command,
// so `x=$(anx url <ref>)` works. It is empty for every other command.
func bareOutput(command string, result *commandResult, value any) string {
	switch command {
	case "url":
		return anyString(asMap(value)["url"])
	case "host token":
		return anyString(asMap(value)["token"])
	case "work receipt":
		return anyString(asMap(asMap(value)["event"])["id"])
	case "link", "secret get --reveal":
		return result.Text
	}
	if isDocumentResult(command, result) {
		return result.Text
	}
	return ""
}

// keepsEmptyFields lists commands whose result is a raw API body or a document
// that is edited and sent back, where a missing field differs from an empty one.
func keepsEmptyFields(command string) bool {
	switch command {
	case "api", "api call", "report init", "report schema":
		return true
	}
	return false
}

// leadingWords joins the command words that come before the first flag.
func leadingWords(args []string) string {
	for i, arg := range args {
		if strings.HasPrefix(arg, "-") {
			args = args[:i]
			break
		}
	}
	return strings.Join(args, " ")
}

func boolPtr(value bool) *bool { return &value }

func parseOutputMode(raw string) (text bool, err error) {
	switch strings.TrimSpace(raw) {
	case "json":
		return false, nil
	case "text":
		return true, nil
	}
	return false, errnorm.Usage("invalid_flags", fmt.Sprintf("--output must be json or text, not %q", raw))
}

func (a *App) renderError(identity machineCommandIdentity, jsonMode bool, err error) int {
	normalized := errnorm.Normalize(err)
	errnorm.EnrichForCommand(normalized, identity.CommandID)
	details := normalized.Details
	if strings.TrimSpace(normalized.Hint) != "" {
		copyDetails, ok := details.(map[string]any)
		if !ok {
			copyDetails = map[string]any{}
		}
		copyDetails["hint"] = normalized.Hint
		details = copyDetails
	}
	phase, writeSent := a.writes.phase()
	exitCode := errnorm.ExitCode(err)
	next, message := errorNext(identity.Command, normalized), normalized.Message
	// A repair that is not one command still belongs on the line.
	if hint := strings.TrimSpace(normalized.Hint); next == "" && hint != "" && !strings.Contains(message, hint) {
		message = strings.TrimRight(message, ". ") + ". " + hint
	}
	if writeErr := output.WriteError(a.Stderr, output.ErrorPayload{
		Code:      normalized.Code,
		Message:   message,
		Retryable: errnorm.RecoverableValue(normalized),
		ExitCode:  exitCode,
		Details:   details,
		Next:      next,
		Phase:     phase,
		WriteSent: writeSent,
	}, jsonMode, a.detailedErrors); writeErr != nil {
		fmt.Fprintf(os.Stderr, "warning: output write failed: %v\n", writeErr)
	}
	return exitCode
}
