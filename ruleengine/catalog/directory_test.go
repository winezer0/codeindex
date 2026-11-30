package catalog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

// TestResolveUserDirectory verifies precedence, empty directories and missing save destinations.
func TestResolveUserDirectory(t *testing.T) {
	for _, test := range []struct {
		name, explicit, source, target string
		executableRules, workingRules  bool
	}{
		{name: "neither exists", source: DirectoryDefault, target: "bin/rules"},
		{name: "working exists", workingRules: true, source: DirectoryWorking, target: "work/rules"},
		{name: "executable exists", executableRules: true, source: DirectoryExecutable, target: "bin/rules"},
		{name: "empty executable wins", executableRules: true, workingRules: true, source: DirectoryExecutable, target: "bin/rules"},
		{name: "missing explicit wins", explicit: "custom/nested", executableRules: true, workingRules: true, source: DirectoryExplicit, target: "work/custom/nested"},
		{name: "explicit dot", explicit: ".", executableRules: true, source: DirectoryExplicit, target: "work"},
		{name: "explicit parent", explicit: "../external", workingRules: true, source: DirectoryExplicit, target: "external"},
		{name: "explicit absolute", explicit: "ABSOLUTE", executableRules: true, source: DirectoryExplicit, target: "external"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			executable := filepath.Join(root, "bin", "app.exe")
			working := filepath.Join(root, "work")
			require.NoError(t, os.MkdirAll(filepath.Dir(executable), 0755))
			require.NoError(t, os.MkdirAll(working, 0755))
			if test.executableRules {
				require.NoError(t, os.MkdirAll(filepath.Join(root, "bin", "rules"), 0755))
			}
			if test.workingRules {
				require.NoError(t, os.MkdirAll(filepath.Join(working, "rules"), 0755))
				require.NoError(t, os.WriteFile(filepath.Join(working, "rules", "ignored.yaml"), []byte("invalid rule"), 0600))
			}
			explicit := test.explicit
			if explicit == "ABSOLUTE" {
				explicit = filepath.Join(root, "external")
			}
			selected, err := resolveUserDirectory(explicit, executable, working)
			require.NoError(t, err)
			require.Equal(t, UserDirectory{Path: filepath.Join(root, filepath.FromSlash(test.target)), Source: test.source}, selected)
			if test.source == DirectoryDefault || test.explicit == "custom/nested" || test.explicit == "ABSOLUTE" {
				require.NoDirExists(t, selected.Path)
			}
			if test.name == "empty executable wins" {
				rules, err := New(scanconfig.RuleConfig{UserDir: selected.Path}).Load()
				require.NoError(t, err, "the invalid working-directory rule must not be merged")
				require.NotEmpty(t, rules.Rules)
			}
		})
	}
}

// TestResolveUserDirectoryRejectsInvalidPaths prevents silent fallback from broken candidates.
func TestResolveUserDirectoryRejectsInvalidPaths(t *testing.T) {
	for _, test := range []string{"explicit file", "executable file", "working file", "file ancestor", "invalid path"} {
		t.Run(test, func(t *testing.T) {
			root := t.TempDir()
			executable := filepath.Join(root, "bin", "app.exe")
			working := filepath.Join(root, "work")
			require.NoError(t, os.MkdirAll(filepath.Dir(executable), 0755))
			require.NoError(t, os.MkdirAll(working, 0755))
			explicit, invalid := "", filepath.Join(root, "file")
			switch test {
			case "explicit file":
				explicit = invalid
			case "executable file":
				invalid = filepath.Join(filepath.Dir(executable), "rules")
				// A valid fallback must not hide the executable candidate error.
				require.NoError(t, os.MkdirAll(filepath.Join(working, "rules"), 0755))
			case "working file":
				invalid = filepath.Join(working, "rules")
			case "file ancestor":
				explicit = filepath.Join(invalid, "missing", "rules")
			case "invalid path":
				explicit = "invalid\x00path"
			}
			require.NoError(t, os.WriteFile(invalid, []byte("not a directory"), 0600))
			_, err := resolveUserDirectory(explicit, executable, working)
			require.ErrorContains(t, err, "rule directory:")
		})
	}
}

// TestResolveUserDirectoryEnvironment verifies the public entrypoint and lazy save layout.
func TestResolveUserDirectoryEnvironment(t *testing.T) {
	working := t.TempDir()
	t.Chdir(working)
	selected, err := ResolveUserDirectory("custom")
	require.NoError(t, err)
	require.Equal(t, UserDirectory{Path: filepath.Join(working, "custom"), Source: DirectoryExplicit}, selected)
	require.NoDirExists(t, selected.Path)
	disabled := false
	catalog := New(scanconfig.RuleConfig{UserDir: selected.Path, BuiltinEnabled: &disabled})
	current := rule.Rule{ID: "custom-rule", Name: "Custom", Description: "Test saving a definition", Severity: rule.SeverityHigh, Category: "custom", Mode: rule.ModeNone, ConfirmationKind: "secret", Locate: rule.LocateCode, Sinks: []string{"secret"}}
	saved, err := catalog.Save(current, "")
	require.NoError(t, err)
	require.Equal(t, current.ID, saved.Rule.ID)
	require.FileExists(t, filepath.Join(selected.Path, "any", "custom-rule.yaml"))
	require.NoDirExists(t, filepath.Join(selected.Path, "user"))
	loaded, err := catalog.Load()
	require.NoError(t, err)
	require.Equal(t, []rule.Rule{saved.Rule}, loaded.Rules)
	defaults, err := ResolveUserDirectory("")
	require.NoError(t, err)
	require.True(t, filepath.IsAbs(defaults.Path))
}
