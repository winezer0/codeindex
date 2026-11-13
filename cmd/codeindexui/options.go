package main

import (
	"errors"
	"flag"
	"os"

	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

const (
	portFlag               = "port"
	portFlagHelp           = "HTTP port on localhost"
	rulesDirectoryFlag     = "rules-dir"
	rulesDirectoryFlagHelp = "User rule directory (default: executable rules, then working-directory rules)"
	optionsName            = "codeindexui"
	unexpectedArguments    = "codeindexui: unexpected positional arguments"
	invalidPort            = "codeindexui: port must be between 1 and 65535"
)

// workbenchOptions contains command-line settings without a configuration-file dependency.
type workbenchOptions struct {
	Port int
	Rule scanconfig.RuleConfig
}

// parseWorkbenchOptions parses startup flags without reading or writing configuration files.
func parseWorkbenchOptions(args []string) (workbenchOptions, error) {
	options := workbenchOptions{}
	flags := flag.NewFlagSet(optionsName, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.IntVar(&options.Port, portFlag, defaultPort, portFlagHelp)
	flags.StringVar(&options.Rule.UserDir, rulesDirectoryFlag, "", rulesDirectoryFlagHelp)
	if err := flags.Parse(args); err != nil {
		return options, err
	}
	if flags.NArg() != 0 {
		return options, errors.New(unexpectedArguments)
	}
	if options.Port < 1 || options.Port > 65535 {
		return options, errors.New(invalidPort)
	}
	return options, nil
}
