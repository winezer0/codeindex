package main

import (
	"context"
	"flag"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

// TestWorkbenchOptions verifies the supported CLI contract and rejects configuration-file flags.
func TestWorkbenchOptions(t *testing.T) {
	for _, test := range []struct {
		name      string
		args      []string
		port      int
		directory string
		errorText string
	}{
		{name: "defaults", port: defaultPort},
		{name: "explicit", args: []string{"--port", "8085", "--rules-dir", "custom/rules"}, port: 8085, directory: "custom/rules"},
		{name: "builtin false flag removed", args: []string{"--builtin-rules=false"}, errorText: "flag provided but not defined: -builtin-rules"},
		{name: "builtin true flag removed", args: []string{"--builtin-rules=true"}, errorText: "flag provided but not defined: -builtin-rules"},
		{name: "config removed", args: []string{"--config", "config.yaml"}, errorText: "flag provided but not defined: -config"},
		{name: "unknown", args: []string{"--unknown"}, errorText: "flag provided but not defined: -unknown"},
		{name: "missing directory", args: []string{"--rules-dir"}, errorText: "flag needs an argument: -rules-dir"},
		{name: "positional argument", args: []string{"rules"}, errorText: unexpectedArguments},
		{name: "port zero", args: []string{"--port=0"}, errorText: invalidPort},
		{name: "port overflow", args: []string{"--port=65536"}, errorText: invalidPort},
	} {
		t.Run(test.name, func(t *testing.T) {
			options, err := parseWorkbenchOptions(test.args)
			if test.errorText != "" {
				require.ErrorContains(t, err, test.errorText)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.port, options.Port)
			require.Equal(t, test.directory, options.Rule.UserDir)
			require.True(t, options.Rule.BuiltinsEnabled())
		})
	}
	_, err := parseWorkbenchOptions([]string{"--help"})
	require.ErrorIs(t, err, flag.ErrHelp)
}

// TestWorkbenchShutdown verifies cancellation closes resources without creating a rule directory.
func TestWorkbenchShutdown(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "rules")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.NoError(t, serveWorkbench(ctx, workbenchOptions{Rule: scanconfig.RuleConfig{UserDir: directory}}))
	require.NoDirExists(t, directory)
}

// TestWorkbenchMainHelp verifies the executable treats requested help as a successful exit.
func TestWorkbenchMainHelp(t *testing.T) {
	previous := os.Args
	os.Args = []string{"codeindexui", "--help"}
	t.Cleanup(func() { os.Args = previous })
	main()
}

// TestWorkbenchStartupErrors verifies flag forwarding and cleanup after startup failures.
func TestWorkbenchStartupErrors(t *testing.T) {
	for _, name := range []string{"removed config flag", "invalid rule path", "occupied port"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			args := []string{"--rules-dir", filepath.Join(root, "rules")}
			expected := ""
			switch name {
			case "removed config flag":
				args = []string{"--config", "config.yaml"}
				expected = "flag provided but not defined: -config"
			case "invalid rule path":
				require.NoError(t, os.WriteFile(args[1], []byte("file"), 0600))
				expected = "rule directory:"
			case "occupied port":
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, listener.Close()) })
				args = append(args, "--port", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
			}
			previous := os.Args
			os.Args = append([]string{"codeindexui"}, args...)
			t.Cleanup(func() { os.Args = previous })
			err := run()
			if expected != "" {
				require.ErrorContains(t, err, expected)
				return
			}
			var networkError *net.OpError
			require.ErrorAs(t, err, &networkError)
			require.Equal(t, "listen", networkError.Op)
			require.NoDirExists(t, args[1], "a failed startup must not create a rule directory")
		})
	}
}
