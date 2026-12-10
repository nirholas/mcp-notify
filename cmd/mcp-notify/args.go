package main

import (
	"flag"
	"fmt"
	"io"
)

// parseArgs reads the daemon's command line. The only option is the config
// file path; an empty result means "search the default locations". Anything
// else is an error so a mistyped flag is not silently ignored.
func parseArgs(args []string, out io.Writer) (string, error) {
	fs := flag.NewFlagSet("mcp-notify", flag.ContinueOnError)
	fs.SetOutput(out)
	configPath := fs.String("config", "", "path to the YAML config file (default: config.yaml in ., /app, /etc/mcp-notify or ~/.mcp-notify)")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return "", fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return *configPath, nil
}
