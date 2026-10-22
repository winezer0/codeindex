package testdata_indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexer_KotlinCandidateBoundaries checks complete targets and exclusion evidence.
// This small fixture regression protects core resolution and stays enabled in short mode.
func TestIndexer_KotlinCandidateBoundaries(t *testing.T) {
	type expectedCall struct {
		arity     int
		line      int
		col       int
		local     bool
		builtin   bool
		exclusion string
	}
	tests := []struct {
		name    string
		fixture string
		calls   map[string]expectedCall
	}{
		{"builtin arity", otherFixturePath("kotlin-builtin-arity"), map[string]expectedCall{
			"invalidCall":   {line: 1, col: 21, exclusion: basetypes.CandidateExclusionArityConflict},
			"validBlock":    {arity: 1, line: 2, col: 20, builtin: true},
			"validArgument": {arity: 1, line: 3, col: 23, builtin: true},
		}},
		{"cross-file private", otherFixturePath("callable-visibility", "kotlin-cross-file"), map[string]expectedCall{
			"Caller": {line: 1, col: 16, exclusion: basetypes.CandidateExclusionAccessScopeConflict},
		}},
		{"same-file private", otherFixturePath("callable-visibility", "kotlin-same-file"), map[string]expectedCall{
			"Caller": {line: 2, col: 16, local: true},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			edges, nodes, _, _, _, failed, _, _ := indexerRun(t, tc.fixture)
			require.Zero(t, failed)
			byID := make(map[string]*basetypes.Node)
			var localRun *basetypes.Node
			for _, node := range nodes {
				byID[node.ID] = node
				if node.Kind == basetypes.KindFunction && node.Name == "run" && node.FilePath != "" {
					localRun = node
				}
			}
			for _, edge := range edges {
				if edge.Kind != basetypes.EdgeCalls {
					continue
				}
				caller := byID[edge.From]
				require.NotNil(t, caller)
				want, ok := tc.calls[caller.Name]
				require.True(t, ok, "unexpected call from %s", caller.Name)
				delete(tc.calls, caller.Name)
				require.NotEmpty(t, caller.ScopeID)
				require.Equal(t, caller.FilePath, edge.SourceFile)
				require.Equal(t, want.line, edge.Line)
				require.Equal(t, want.col, edge.SourceCol)
				require.Equal(t, basetypes.ArityPtr(basetypes.ExactArity(want.arity)), edge.ArgCount)
				builtinTarget := basetypes.ToNode{
					Name: "run", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageKotlin,
					ScopeID: caller.ScopeID, SystemLayer: basetypes.SystemLayerBuiltin,
					ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1)), IsResolved: true,
				}
				expectedID := builtinTarget.ToNodeID()
				if want.local {
					require.NotNil(t, localRun)
					require.Equal(t, caller.ScopeID, localRun.ScopeID)
					require.Equal(t, "Main.kt", localRun.FilePath)
					expectedID = localRun.ID
				}
				if !want.local && !want.builtin {
					target := basetypes.ToNode{
						Name: "run", Method: "run", TypeName: "*", NodeKind: basetypes.KindMethod,
						Language: basetypes.LanguageKotlin, ScopeID: caller.ScopeID,
						ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0)),
					}
					expectedID = target.ToNodeID()
					require.Nil(t, byID[edge.To])
				} else {
					target := byID[edge.To]
					require.NotNil(t, target)
					require.Equal(t, caller.ScopeID, target.ScopeID)
					require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
				}
				require.Equal(t, expectedID, edge.To)
				candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
				require.NoError(t, err)
				require.Empty(t, candidates)
				exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
				require.NoError(t, err)
				if want.exclusion == "" {
					require.Empty(t, exclusions)
					continue
				}
				require.Len(t, exclusions, 1)
				excludedID := builtinTarget.ToNodeID()
				if !want.builtin && localRun != nil {
					excludedID = localRun.ID
				}
				require.Equal(t, excludedID, exclusions[0].CandidateID)
				require.Equal(t, want.exclusion, exclusions[0].Reason)
			}
			require.Empty(t, tc.calls, "expected calls were not emitted")
		})
	}
}
