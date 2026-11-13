package traverse

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// BenchmarkEvidenceIdentity compares query identities with the checkpoint's full-edge JSON algorithm.
func BenchmarkEvidenceIdentity(b *testing.B) {
	edges := make([]*basetypes.Edge, 512)
	for index := range edges {
		edges[index] = &basetypes.Edge{From: "a", To: fmt.Sprint(index), Kind: basetypes.EdgeCalls,
			Line: index, Origin: basetypes.OriginASTResolved,
			Meta: map[string]any{basetypes.MetaResolverReason: strings.Repeat("x", 1024)}}
	}
	b.Run("checkpoint_full_json", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			checkpointUniqueEdges(edges)
		}
	})
	b.Run("semantic_cold", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := uniqueEdges(edges); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("query_cache_reuse", func(b *testing.B) {
		cache := newEdgeIdentityCache()
		if _, err := cache.retain(edges, false); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := cache.retain(edges, false); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// checkpointUniqueEdges reproduces eff78d2d for serializable benchmark inputs only.
func checkpointUniqueEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	seen := make(map[string]struct{}, len(edges))
	out := make([]*basetypes.Edge, 0, len(edges))
	keys := make(map[*basetypes.Edge]string, len(edges))
	for _, edge := range edges {
		clone := *edge
		clone.Vias = nil
		encoded, err := json.Marshal(clone)
		if err != nil {
			panic(err)
		}
		key := string(encoded)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key], keys[edge] = struct{}{}, key
		out = append(out, edge)
	}
	sort.SliceStable(out, func(i, j int) bool { return keys[out[i]] < keys[out[j]] })
	return out
}
