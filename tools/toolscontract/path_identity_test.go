package toolscontract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/parser/basetypes"
)

// TestEvidencePathIdentity keeps occurrence and argument slots while ignoring path labels.
func TestEvidencePathIdentity(t *testing.T) {
	base := GraphPath{NodeIDs: []string{"a", "b"}, Edges: []EdgeInfo{{From: "a", To: "b", Kind: basetypes.EdgeArgOf, Line: 10, HasArgIndex: true, ArgIndex: 1}}}
	want, err := EvidencePathID(base)
	require.NoError(t, err)
	for _, test := range []struct {
		name   string
		change func(*GraphPath)
	}{
		{"call location", func(p *GraphPath) { p.Edges[0].Line++ }},
		{"argument", func(p *GraphPath) { p.Edges[0].ArgIndex++ }},
		{"origin", func(p *GraphPath) { p.Edges[0].Origin = "test-origin" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			other := CloneGraphPath(base)
			test.change(&other)
			got, err := EvidencePathID(other)
			require.NoError(t, err)
			require.NotEqual(t, want, got)
		})
	}
	other := CloneGraphPath(base)
	other.ID, other.Explanations = "different", []string{"annotation"}
	got, err := EvidencePathID(other)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.True(t, ContainsEvidencePath(base, other))
	other.Edges[0].To = "missing"
	_, err = EvidencePathID(other)
	require.Error(t, err)
	require.False(t, ContainsEvidencePath(base, other))
	_, err = EvidencePathID(GraphPath{})
	require.Error(t, err)
}

// TestContainsEvidencePath distinguishes continuous fragments from internal shortcuts.
func TestContainsEvidencePath(t *testing.T) {
	path := GraphPath{NodeIDs: []string{"a", "b", "c"}, Edges: []EdgeInfo{{From: "a", To: "b"}, {From: "b", To: "c"}}}
	require.True(t, ContainsEvidencePath(path, GraphPath{NodeIDs: []string{"b", "c"}, Edges: path.Edges[1:]}))
	require.False(t, ContainsEvidencePath(path, GraphPath{NodeIDs: []string{"a", "c"}, Edges: []EdgeInfo{{From: "a", To: "c"}}}))
	require.False(t, ContainsEvidencePath(GraphPath{}, path))
}

// TestNativeEvidencePathID checks complete node order and canonical encoding.
func TestNativeEvidencePathID(t *testing.T) {
	repeated := GraphPath{
		NodeIDs: []string{"a", "a", "b"},
		Edges:   []EdgeInfo{{From: "a", To: "a"}, {From: "a", To: "b"}},
	}
	id, err := EvidencePathID(repeated)
	require.NoError(t, err)
	_, err = basetypes.ParseNativeID(id)
	require.NoError(t, err)

	relations, err := evidencePathRelations(repeated)
	require.NoError(t, err)
	require.Equal(t, chaindedup.StrictPathID(repeated.NodeIDs, relations), id)
	require.NotEqual(t, chaindedup.StrictPathID([]string{"a", "b"}, relations), id)

	id, err = EvidencePathID(GraphPath{NodeIDs: []string{""}})
	require.ErrorIs(t, err, errInvalidEvidencePath)
	require.Empty(t, id)
}

// TestSameEvidencePath distinguishes repeated nodes and fails on invalid input.
func TestSameEvidencePath(t *testing.T) {
	first := GraphPath{NodeIDs: []string{"a", "b"}, Edges: []EdgeInfo{{From: "a", To: "b"}}}
	different := CloneGraphPath(first)
	different.Edges[0].Line++
	matches, err := SameEvidencePath(first, different)
	require.NoError(t, err)
	require.False(t, matches)

	single := GraphPath{NodeIDs: []string{"a"}}
	matches, err = SameEvidencePath(first, single)
	require.NoError(t, err)
	require.False(t, matches)

	alias := CloneGraphPath(first)
	alias.ID = "untrusted label"
	matches, err = SameEvidencePath(first, alias)
	require.NoError(t, err)
	require.True(t, matches)

	alias.Edges[0].To = "unrelated"
	_, err = SameEvidencePath(first, alias)
	require.ErrorIs(t, err, errInvalidEvidencePath)
	_, err = SameEvidencePath(alias, first)
	require.ErrorIs(t, err, errInvalidEvidencePath)
}
