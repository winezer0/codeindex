package catalog

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/ruleengine/builtin"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

// TestPolicyLifetime verifies startup defaults, detached slices and application isolation.
func TestPolicyLifetime(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(map[bool]string{true: "enabled", false: "disabled"}[enabled], func(t *testing.T) {
			root := t.TempDir()
			settings := scanconfig.RuleConfig{UserDir: filepath.Join(root, "missing"), BuiltinEnabled: &enabled, DisabledIDs: []string{"startup"}}
			owner := New(settings)
			independent := New(settings)
			settings.DisabledIDs[0] = "changed-config"
			initial, err := owner.Policy()
			require.NoError(t, err)
			require.Equal(t, enabled, initial.BuiltinEnabled)
			require.Equal(t, []string{"startup"}, initial.DisabledIDs)
			require.NotEmpty(t, initial.Revision)
			initial.DisabledIDs[0] = "runtime"
			initial.BuiltinEnabled = !enabled
			unchanged, err := owner.Policy()
			require.NoError(t, err)
			require.Equal(t, []string{"startup"}, unchanged.DisabledIDs)
			updated, err := owner.UpdatePolicy(initial)
			require.NoError(t, err)
			require.NotEqual(t, initial.Revision, updated.Revision)
			initial.DisabledIDs[0] = "changed-input"
			updated.DisabledIDs[0] = "changed-output"
			current, err := owner.Policy()
			require.NoError(t, err)
			require.Equal(t, []string{"runtime"}, current.DisabledIDs)
			require.Equal(t, !enabled, current.BuiltinEnabled)
			conflict, err := owner.UpdatePolicy(initial)
			require.EqualError(t, err, policyRevisionConflict)
			require.Equal(t, current, conflict)
			conflict.DisabledIDs[0] = "changed-conflict"
			again, err := owner.Policy()
			require.NoError(t, err)
			require.Equal(t, current, again)
			separate, err := independent.Policy()
			require.NoError(t, err)
			require.Equal(t, enabled, separate.BuiltinEnabled)
			require.Equal(t, []string{"startup"}, separate.DisabledIDs)
			settings.DisabledIDs[0] = "startup"
			restarted, err := New(settings).Policy()
			require.NoError(t, err)
			require.Equal(t, enabled, restarted.BuiltinEnabled)
			require.Equal(t, []string{"startup"}, restarted.DisabledIDs)
			require.NotEqual(t, current.Revision, restarted.Revision)
			require.NoDirExists(t, settings.UserDir)
			require.NoFileExists(t, filepath.Join(root, "config.yaml"))
			require.NoFileExists(t, filepath.Join(root, "config.yaml.lock"))
		})
	}
}

// TestPolicyConcurrentUpdates admits exactly one writer for a shared revision.
func TestPolicyConcurrentUpdates(t *testing.T) {
	owner := New(scanconfig.RuleConfig{})
	initial, err := owner.Policy()
	require.NoError(t, err)
	const writers = 12
	results := make(chan error, writers)
	var group sync.WaitGroup
	for range writers {
		group.Go(func() {
			_, err := owner.UpdatePolicy(initial)
			results <- err
		})
	}
	group.Wait()
	close(results)
	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
		} else {
			require.EqualError(t, err, policyRevisionConflict)
		}
	}
	require.Equal(t, 1, succeeded)
}

// TestPolicySelection applies live policy after ID replacement and preserves old snapshots.
func TestPolicySelection(t *testing.T) {
	defaults, err := builtin.List()
	require.NoError(t, err)
	owner := New(scanconfig.RuleConfig{UserDir: t.TempDir()})
	replacement := defaults[0].Rule
	replacement.Description = "user replacement"
	savedReplacement, err := owner.Save(replacement, "")
	require.NoError(t, err)
	custom := replacement
	custom.ID = "independent-policy-test"
	savedCustom, err := owner.Save(custom, "")
	require.NoError(t, err)
	before, err := owner.Load()
	require.NoError(t, err)
	policy, err := owner.Policy()
	require.NoError(t, err)
	policy.DisabledIDs = []string{replacement.ID, custom.ID, defaults[1].Rule.ID}
	policy, err = owner.UpdatePolicy(policy)
	require.NoError(t, err)
	after, err := owner.Load()
	require.NoError(t, err)
	for _, id := range policy.DisabledIDs {
		require.Contains(t, before.Sources, id)
		require.NotContains(t, after.Sources, id)
	}
	policy.BuiltinEnabled = false
	policy.DisabledIDs = nil
	policy, err = owner.UpdatePolicy(policy)
	require.NoError(t, err)
	usersOnly, err := owner.Load()
	require.NoError(t, err)
	require.ElementsMatch(t, []rule.Rule{savedReplacement.Rule, savedCustom.Rule}, usersOnly.Rules)
	for _, source := range usersOnly.Sources {
		require.Equal(t, rule.OriginUser, source.Origin)
	}
	policy.BuiltinEnabled = true
	_, err = owner.UpdatePolicy(policy)
	require.NoError(t, err)
	restored, err := owner.Load()
	require.NoError(t, err)
	require.Equal(t, before, restored)
}
