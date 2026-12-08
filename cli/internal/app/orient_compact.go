package app

import "agent-nexus-cli/internal/errnorm"

type orientOptions struct {
	full bool
}

func parseOrientArgs(args []string) (orientOptions, error) {
	fs := newSilentFlagSet("orient")
	full := fs.Bool("full", false, "Request the full brief rollup in JSON mode")
	fs.Bool("upkeep", false, "List every open upkeep suggestion, not only those about your own work")
	if err := fs.Parse(args); err != nil {
		return orientOptions{}, errnorm.Usage("invalid_flags", err.Error())
	}
	if len(fs.Args()) != 0 {
		return orientOptions{}, errnorm.Usage("invalid_args", "orient takes no positional arguments")
	}
	return orientOptions{full: *full}, nil
}

// orientRollupQuery asks for the compact brief in JSON mode. Text mode and
// --full omit the parameter so the server default (full) is unchanged.
func orientRollupQuery(jsonMode, full bool) []queryParam {
	if jsonMode && !full {
		return []queryParam{{name: "rollup", values: []string{"summary"}}}
	}
	return nil
}
