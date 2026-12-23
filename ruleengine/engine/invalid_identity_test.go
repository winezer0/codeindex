package engine

import (
	"testing"

	"github.com/stretchr/testify/require"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/parser/basetypes"
)

// TestInvalidIdentityCannotRemoveFindings guards legacy callers that construct DTOs directly.
func TestInvalidIdentityCannotRemoveFindings(t *testing.T) {
	first := nodeSequenceFinding("rule", 0.8, "first", "a", "b")
	second := nodeSequenceFinding("rule", 0.8, "second", "a", "b")
	for _, finding := range []*types.Finding{first, second} {
		finding.Path[0].Edge.Kind = basetypes.EdgeCalls
		finding.Path[0].Edge.Meta = map[string]any{"invalid": make(chan int)}
		require.Empty(t, findingIdentity(finding))
	}
	require.Len(t, dedupFindings([]*types.Finding{first, second}), 2)
	for _, policy := range []PathRetentionPolicy{PathRetentionSemanticDedup, PathRetentionCoveredPathDedup} {
		require.Len(t, retainPaths([]*types.Finding{first, second}, policy), 2)
	}
}
