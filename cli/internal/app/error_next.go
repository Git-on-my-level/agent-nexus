// The one recovery command an error line names. It must always be runnable as
// printed: a read-only command or a help topic that exists.

package app

import (
	"regexp"
	"sort"
	"strings"

	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
)

const maxErrorNextBytes = 140

var backtickedCommand = regexp.MustCompile("`(anx [^`]+)`")

func (a *App) errorNext(command string, err *errnorm.Error) string {
	words := commandWords(a.argv)
	if err.Code == "unknown_command" || err.Code == "unknown_subcommand" {
		return unknownCommandNext(words)
	}
	if err.Code == "identity_unresolved" {
		return "anx doctor" // It lists the agent names known on this machine.
	}
	for _, next := range deriveErrorActions(command, err) {
		if line := output.ShellJoin(next.Argv); len(line) <= maxErrorNextBytes {
			return line
		}
	}
	topic := longestHelpTopic(words)
	if topic == "" && len(words) == 0 {
		topic = longestHelpTopic(strings.Fields(command))
	}
	help := strings.TrimSpace("anx help " + topic)
	if err.Kind == errnorm.KindUsage {
		return help
	}
	for _, match := range backtickedCommand.FindAllStringSubmatch(err.Hint, -1) {
		if !strings.ContainsAny(match[1], "<>") && len(match[1]) <= maxErrorNextBytes {
			return match[1]
		}
	}
	switch {
	case err.Code == "outcome_unknown":
		return "anx orient"
	case errnorm.ExitCode(err) == 5:
		return "anx auth whoami"
	case errnorm.Retryable(err):
		return "anx doctor"
	}
	return help
}

// commandWords returns the leading command path of argv: global flags are
// skipped and the first local flag ends it.
func commandWords(argv []string) []string {
	words := []string{}
	for i := 0; i < len(argv) && len(words) < 4; i++ {
		token := strings.TrimSpace(argv[i])
		name, _, inline, isFlag := parseLongOptionToken(token)
		if !isFlag {
			words = append(words, token)
			continue
		}
		switch name {
		case "base-url", "workspace", "as", "config-dir", "timeout", "output":
			if !inline {
				i++
			}
		case "json", "text", "no-color", "verbose", "headers", "create-persona", "help", "h":
		default:
			return words
		}
	}
	return words
}

// longestHelpTopic returns the longest prefix of words that has a help topic.
func longestHelpTopic(words []string) string {
	if len(words) > 0 && words[0] == "help" {
		words = words[1:]
	}
	for end := len(words); end > 0; end-- {
		topic := strings.Join(words[:end], " ")
		if _, ok := helpTopicText(topic); ok {
			return topic
		}
	}
	return ""
}

func unknownCommandNext(words []string) string {
	if len(words) > 0 && words[0] == "help" {
		words = words[1:]
	}
	if len(words) > 0 && isDiagnosticGroup(words[0]) {
		words = append([]string{"debug"}, words...)
		if _, ok := helpTopicText(strings.Join(words, " ")); ok {
			return "anx help " + strings.Join(words, " ")
		}
	}
	group := ""
	for end := 1; end < len(words); end++ {
		if len(subcommandNames(strings.Join(words[:end], " "))) > 0 {
			group = strings.Join(words[:end], " ")
		}
	}
	unknown := ""
	if depth := len(strings.Fields(group)); depth < len(words) {
		unknown = strings.ToLower(words[depth])
	}
	if group == "work" && (unknown == "note" || unknown == "done" || unknown == "context") {
		return "anx help " + unknown // These moved to top-level verbs.
	}
	if closest := closestCommand(unknown, subcommandNames(group)); closest != "" {
		path := strings.TrimSpace(group + " " + closest)
		if runsBare(path) {
			return "anx " + path
		}
		if _, ok := helpTopicText(path); ok {
			return "anx help " + path
		}
	}
	return strings.TrimSpace("anx help " + longestHelpTopic(strings.Fields(group)))
}

// runsBare reports whether a command is a read that needs no arguments.
func runsBare(path string) bool {
	if commandSideEffectClass(path) != "read_only" {
		return false
	}
	switch path {
	case "orient", "inbox", "doctor", "version", "overview", "tree":
		return true
	}
	parts := strings.Fields(path)
	switch parts[len(parts)-1] {
	case "whoami", "workspaces":
		return true
	case "list":
		switch path {
		case "boards cards list", "work observations list", "work participants list", "debug ref-edges list":
			return false // These need a ref.
		case "attention feedback list":
			return false // Flag specs exist, but no command does.
		}
		return true
	}
	return false
}

// subcommandNames lists the words that may follow group; "" lists root commands.
func subcommandNames(group string) []string {
	names := map[string]bool{}
	prefix := ""
	if group == "" {
		for name := range preflightRootCommands() {
			if !strings.HasPrefix(name, "-") {
				names[name] = true
			}
		}
	} else {
		prefix = group + " "
	}
	for _, topic := range runtimeHelpDocTopics() {
		if topic.Kind == "manual" && (prefix == "" || topic.Path == "host identity") {
			continue // Guides are not commands.
		}
		if rest, ok := strings.CutPrefix(topic.Path, prefix); ok {
			names[strings.Fields(rest)[0]] = true
		}
	}
	for path := range preflightFlagSpecs() {
		if rest, ok := strings.CutPrefix(path, prefix); ok && prefix != "" {
			names[strings.Fields(rest)[0]] = true
		}
	}
	if group == "meta" || group == "debug meta" {
		for _, name := range metaSubcommandSpec.valid {
			names[name] = true
		}
	}
	if group == "debug" {
		for name := range names {
			delete(names, name)
		}
		for _, name := range debugGroups {
			names[name] = true
		}
	} else if rest, ok := strings.CutPrefix(group, "debug "); ok {
		return subcommandNames(rest)
	}
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
