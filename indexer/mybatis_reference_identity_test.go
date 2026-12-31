package indexer_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestMyBatisReferencesRespectNamespace verifies exact cross-file references and duplicate ambiguity.
// Namespace identity is a core publication gate and intentionally remains enabled in short mode.
func TestMyBatisReferencesRespectNamespace(t *testing.T) {
	caller, err := os.ReadFile(otherFixturePath("dynamic-call-evidence/reflection/mybatis/Mapper.xml"))
	require.NoError(t, err)
	target, err := os.ReadFile(otherFixturePath("dynamic-call-evidence/reflection/mybatis/OtherMapper.xml"))
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		for _, ambiguous := range []bool{false, true} {
			name := "unique"
			if ambiguous {
				name = "ambiguous"
			}
			t.Run(backend+"/"+name, func(t *testing.T) {
				files := map[string]string{"Mapper.xml": string(caller), "OtherMapper.xml": string(target)}
				if ambiguous {
					files["DuplicateMapper.xml"] = string(target)
				}
				store, reopen := indexDynamicFixtureFiles(t, backend, files)
				checkMyBatisReferenceIdentity(t, store, ambiguous)
				checkMyBatisReferenceIdentity(t, reopen(), ambiguous)
			})
		}
	}
}

// checkMyBatisReferenceIdentity compares canonical targets and bounded candidates against source declarations.
func checkMyBatisReferenceIdentity(t *testing.T, store graph_store.Store, ambiguous bool) {
	t.Helper()
	local := map[string]string{}
	external := map[string][]string{}
	byID := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		if node.Name != "columns" && node.Name != "record" {
			continue
		}
		byID[node.ID] = node
		switch node.PkgName {
		case "evidence.Mapper":
			local[node.Name] = node.ID
		case "other.Mapper":
			external[node.Name] = append(external[node.Name], node.ID)
		}
	}
	require.Len(t, local, 2)
	seenLocal, seenExternal := map[string]bool{}, map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind != basetypes.EdgeReferences {
			continue
		}
		target := edge.TargetIdentity()
		if node := byID[edge.To]; node != nil {
			target = node.IdentityTarget()
		}
		name := target.Name
		require.NotEmpty(t, name, "reference %s has neither a declaration nor virtual identity facts", edge.To)
		reference, _ := edge.Meta[basetypes.MetaMybatisRefID].(string)
		if reference == "" {
			reference, _ = edge.Meta[basetypes.MetaMybatisResultMap].(string)
		}
		if !strings.HasPrefix(reference, "other.Mapper.") {
			seenLocal[name] = true
			require.Equal(t, local[name], edge.To)
			continue
		}
		seenExternal[name] = true
		if !ambiguous {
			require.Len(t, external[name], 1)
			require.Equal(t, external[name][0], edge.To)
			require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
			continue
		}
		require.True(t, edge.HasUnresolvedTarget())
		require.Equal(t, "other.Mapper", target.PkgName)
		candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
		require.NoError(t, err)
		var ids []string
		for _, candidate := range candidates {
			ids = append(ids, candidate.CandidateID)
		}
		require.Len(t, external[name], 2)
		require.ElementsMatch(t, external[name], ids)
	}
	require.Equal(t, map[string]bool{"columns": true, "record": true}, seenLocal)
	require.Equal(t, map[string]bool{"columns": true, "record": true}, seenExternal)
}
