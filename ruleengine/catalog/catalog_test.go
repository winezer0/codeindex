package catalog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/ruleengine/builtin"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

// TestEffectiveCatalog exercises replacement, source switches and post-merge disablement.
func TestEffectiveCatalog(t *testing.T) {
	defaults, err := builtin.List()
	require.NoError(t, err)
	for _, scenario := range []string{"enabled", "disabled", "disabled_id", "replacement", "delete", "invalid", "snapshot"} {
		t.Run(scenario, func(t *testing.T) {
			enabled := scenario != "disabled"
			settings := scanconfig.RuleConfig{UserDir: t.TempDir(), BuiltinEnabled: &enabled}
			if scenario == "disabled_id" {
				settings.DisabledIDs = []string{defaults[0].Rule.ID}
			}
			catalog := New(settings)
			current := defaults[0].Rule
			current.Description = "user replacement"
			if scenario == "replacement" || scenario == "delete" || scenario == "snapshot" || scenario == "disabled" {
				saved, err := catalog.Save(current, "")
				require.NoError(t, err)
				if scenario == "delete" {
					require.NoError(t, catalog.Delete(current.ID, saved.Revision))
				}
			}
			if scenario == "invalid" {
				require.NoError(t, os.MkdirAll(filepath.Join(settings.UserDir, "any"), 0755))
				require.NoError(t, os.WriteFile(filepath.Join(settings.UserDir, "any", "bad.yaml"), []byte("rules: [invalid]"), 0600))
				loaded, err := catalog.Load()
				require.NoError(t, err)
				require.Len(t, loaded.Rules, len(defaults))
				return
			}
			loaded, err := catalog.Load()
			require.NoError(t, err)
			byID := map[string]rule.Rule{}
			for _, value := range loaded.Rules {
				byID[value.ID] = value
			}
			switch scenario {
			case "disabled":
				require.Len(t, loaded.Rules, 1)
				require.Equal(t, current.ID, loaded.Rules[0].ID)
				require.Equal(t, "user replacement", loaded.Rules[0].Description)
			case "disabled_id":
				require.NotContains(t, byID, current.ID)
			case "replacement", "snapshot":
				require.Equal(t, "user replacement", byID[current.ID].Description)
				require.Equal(t, "user", loaded.Sources[current.ID].Origin)
			default:
				require.Equal(t, defaults[0].Rule.Description, byID[current.ID].Description)
			}
			if scenario == "snapshot" {
				loaded.Rules[0].Description = "mutated"
				loaded.Sources[current.ID] = rule.RuleSource{}
				again, err := catalog.Load()
				require.NoError(t, err)
				require.Equal(t, "user replacement", again.Rules[0].Description)
				require.Equal(t, "user", again.Sources[current.ID].Origin)
			}
		})
	}
}

// TestCatalogManagementRetainsDisabledOriginals keeps read-only originals visible.
func TestCatalogManagementRetainsDisabledOriginals(t *testing.T) {
	enabled := false
	catalog := New(scanconfig.RuleConfig{UserDir: t.TempDir(), BuiltinEnabled: &enabled})
	entries, err := catalog.List()
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	for _, entry := range entries {
		require.True(t, entry.Disabled)
		require.Equal(t, "builtin", entry.Origin)
	}
	rules, err := catalog.Load()
	require.NoError(t, err)
	require.Empty(t, rules.Rules)
	policy, err := catalog.Policy()
	require.NoError(t, err)
	policy.BuiltinEnabled = true
	_, err = catalog.UpdatePolicy(policy)
	require.NoError(t, err)
	rules, err = catalog.Load()
	require.NoError(t, err)
	require.NotEmpty(t, rules.Rules)
}

// TestReplacementUpgradeWarning preserves reviewed builtin revisions across restarts.
func TestReplacementUpgradeWarning(t *testing.T) {
	settings := scanconfig.RuleConfig{UserDir: t.TempDir()}
	source := New(settings)
	defaults, err := builtin.List()
	require.NoError(t, err)
	current := defaults[0].Rule
	_, err = source.files.SaveWithBuiltinRevision(current, "", "older-bundle-revision")
	require.NoError(t, err)
	entries, err := New(settings).List()
	require.NoError(t, err)
	require.True(t, entries[0].BuiltinChanged)
	require.Equal(t, "older-bundle-revision", entries[0].BaseRevision)
	_, err = source.Save(current, entries[0].Revision)
	require.NoError(t, err)
	entries, err = New(settings).List()
	require.NoError(t, err)
	require.False(t, entries[0].BuiltinChanged)
	require.Equal(t, defaults[0].Revision, entries[0].BaseRevision)
}
