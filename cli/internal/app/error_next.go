// The single runnable command an error line suggests.

package app

import (
	"regexp"
	"strings"

	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
)

var quotedCommand = regexp.MustCompile("`(anx [^`]*)`")

// errorNext returns one command that runs as printed, or "".
func errorNext(command string, err *errnorm.Error) string {
	for _, next := range deriveErrorActions(command, err) {
		// Never suggest a guessed write; point at its help instead.
		if next.Label == "Did you mean" && next.Mutates {
			return helpCommandFor(strings.Join(next.Argv[1:], " "))
		}
		return output.ShellJoin(next.Argv)
	}
	if err.Code == "identity_unresolved" {
		return "anx doctor" // the message says how to choose a name
	}
	if err.Kind == errnorm.KindUsage {
		return helpCommandFor(command)
	}
	for _, match := range quotedCommand.FindAllStringSubmatch(err.Hint, -1) {
		if !strings.ContainsAny(match[1], "<>$[|") && !strings.Contains(match[1], "...") {
			return match[1]
		}
	}
	if err.Kind == errnorm.KindNetwork {
		return "anx doctor"
	}
	return ""
}

// helpCommandFor names the most specific help topic that exists for command.
func helpCommandFor(command string) string {
	parts := strings.Fields(command)
	for ; len(parts) > 0; parts = parts[:len(parts)-1] {
		if parts[0] == "help" || parts[0] == "root" {
			break
		}
		if _, ok := helpTopicText(strings.Join(parts, " ")); ok {
			return "anx help " + strings.Join(parts, " ")
		}
	}
	return "anx help"
}
