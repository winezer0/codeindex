package testdata_indexer_test

import (
	"fmt"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// assertCppNominalCandidates checks formerly truncated sites against complete source candidate identities.
func assertCppNominalCandidates(t *testing.T, edges []*basetypes.Edge, byID map[string]*basetypes.Node) {
	t.Helper()
	sites := map[string]string{
		"tinyxml2.cpp:880:19": "ShallowClone", "xmltest.cpp:1429:20": "ShallowClone",
		"xmltest.cpp:1440:38": "ShallowEqual", "xmltest.cpp:1598:16": "ShallowEqual",
		"xmltest.cpp:1709:12": "ShallowEqual", "xmltest.cpp:1711:12": "ShallowEqual",
	}
	positions := map[string][]int{
		"ShallowClone": {888, 1273, 1322, 1371, 1419, 2117, 1927},
		"ShallowEqual": {911, 1284, 1332, 1381, 1429, 2130, 1930},
	}
	owners := []string{"XMLNode", "XMLText", "XMLComment", "XMLDeclaration", "XMLUnknown", "XMLElement", "XMLDocument"}
	seen := map[string]bool{}
	for _, edge := range edges {
		key := fmt.Sprintf("%s:%d:%d", edge.SourceFile, edge.Line, edge.SourceCol)
		name := sites[key]
		if edge.Kind != basetypes.EdgeCalls || name == "" {
			continue
		}
		require.False(t, seen[key], "duplicate primary call at %s", key)
		seen[key] = true
		require.False(t, basetypes.ToNodeFromID(edge.To).IsResolved, "virtual receiver remains unconfirmed")
		require.NotEqual(t, basetypes.CandidateStatusTruncated, edge.Meta[basetypes.MetaCandidateStatus])
		candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
		require.NoError(t, err)
		var actual, expected []string
		for _, candidate := range candidates {
			node := byID[candidate.CandidateID]
			require.NotNil(t, node)
			actual = append(actual, fmt.Sprintf("%s:%d:%s", node.FilePath, node.StartLine, node.QualName))
		}
		for i, line := range positions[name] {
			file := "tinyxml2.cpp"
			if i == 0 || i == 6 {
				file = "tinyxml2.h"
			}
			expected = append(expected, fmt.Sprintf("%s:%d:tinyxml2::%s::%s", file, line, owners[i], name))
		}
		sort.Strings(actual)
		sort.Strings(expected)
		require.Equal(t, expected, actual, "complete source candidate identities at %s", key)
	}
	require.Len(t, seen, len(sites))
}
