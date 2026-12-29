package analysiscontract

import (
	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"strings"
	"testing"
)

// TestSystemEnvironmentSnapshotInvalidatesChangedTargets preserves runtime evidence across reuse checks.
func TestSystemEnvironmentSnapshotInvalidatesChangedTargets(t *testing.T) {
	base := ContractSnapshotWithIndexCapabilities(false, false)
	environments := map[string]basetypes.SystemEnvironment{"python": {Version: "3.10", Platform: "linux"}}
	snapshot, err := SystemEnvironmentSnapshot(base, environments)
	require.NoError(t, err)
	require.False(t, ContractStale(snapshot))
	require.True(t, SystemEnvironmentContractMatches(snapshot, environments))
	require.False(t, SystemEnvironmentContractMatches(snapshot, nil))
	require.False(t, SystemEnvironmentContractMatches(snapshot, map[string]basetypes.SystemEnvironment{"python": {Version: "3.8", Platform: "linux"}}))
	require.False(t, SystemEnvironmentContractMatches(snapshot, map[string]basetypes.SystemEnvironment{"python": {Version: "3.10", Platform: "windows"}}))
	require.True(t, SystemEnvironmentContractMatches(base, map[string]basetypes.SystemEnvironment{"python": {}}))
	require.False(t, SystemEnvironmentContractMatches("invalid", environments))
	_, err = SystemEnvironmentSnapshot("invalid", environments)
	require.Error(t, err)
	invalid := map[string]basetypes.SystemEnvironment{"python": {Version: "3.x"}}
	_, err = SystemEnvironmentSnapshot(base, invalid)
	require.Error(t, err)
	require.False(t, SystemEnvironmentContractMatches(snapshot, invalid))
	corrupt := strings.Replace(snapshot, "3.10", "3.x", 1)
	require.True(t, ContractStale(corrupt))
	require.False(t, SystemEnvironmentContractMatches(corrupt, invalid))
}
