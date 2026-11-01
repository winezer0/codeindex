package traverse

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestOverlayContextDiscoveryRetainsEnrichedFacts checks discovery beyond ID lookups.
func TestOverlayContextDiscoveryRetainsEnrichedFacts(t *testing.T) {
	ctx := context.Background()
	base := graph_memory.New()
	baseNode := &basetypes.Node{ID: "base", Name: "handler", QualName: "app.handler", FilePath: "routes.go", Kind: basetypes.KindFunction}
	if err := base.AddNodeContext(ctx, baseNode); err != nil {
		t.Fatal(err)
	}
	r, err := newFactsOverlayReader(base, EnrichedFactSet{
		Nodes: []*basetypes.Node{{ID: "overlay", Name: "handler", QualName: "mount.handler", FilePath: "routes.go", Kind: basetypes.KindFunction}},
		Edges: []*basetypes.Edge{{From: "base", To: "overlay", Kind: basetypes.EdgeValueFlow}},
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := r.GetNodeByQualNameContext(ctx, "mount.handler")
	if err != nil || node == nil || node.ID != "overlay" {
		t.Fatalf("qualified overlay = %v, %v", node, err)
	}
	qualified, err := r.GetNodesByQualNamesContext(ctx, []string{"app.handler", "mount.handler"})
	if err != nil || len(qualified) != 2 {
		t.Fatalf("qualified discovery = %v, %v", qualified, err)
	}
	checks := []struct {
		name string
		read func() ([]*basetypes.Node, error)
	}{
		{"name", func() ([]*basetypes.Node, error) { return r.FindNodesByNameContext(ctx, "handler") }},
		{"substring", func() ([]*basetypes.Node, error) { return r.FindNodesByNameContainingContext(ctx, "HAND", 10) }},
		{"file", func() ([]*basetypes.Node, error) { return r.GetFileNodesContext(ctx, "routes.go") }},
		{"kind", func() ([]*basetypes.Node, error) { return r.NodesByKindContext(ctx, basetypes.KindFunction) }},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			nodes, err := check.read()
			if err != nil || len(nodes) != 2 {
				t.Fatalf("discovery = %v, %v", nodes, err)
			}
			ids := map[string]bool{}
			for _, node := range nodes {
				ids[node.ID] = true
			}
			if !ids["base"] || !ids["overlay"] {
				t.Fatalf("lost facts: %v", ids)
			}
		})
	}
	named, err := r.FindNodesByNamesContext(ctx, []string{"handler", "absent"})
	if err != nil || len(named["handler"]) != 2 || len(named["absent"]) != 0 {
		t.Fatalf("batch discovery = %v, %v", named, err)
	}
	edges, err := r.EdgesByKindContext(ctx, basetypes.EdgeValueFlow)
	if err != nil || len(edges) != 1 || edges[0].To != "overlay" {
		t.Fatalf("overlay edges = %v, %v", edges, err)
	}
	count, err := r.EdgeCountContext(ctx)
	if err != nil || count != 1 {
		t.Fatalf("edge count = %d, %v", count, err)
	}
	baseCount, err := base.EdgeCountContext(ctx)
	if err != nil || baseCount != 0 {
		t.Fatalf("base mutated: %d, %v", baseCount, err)
	}
	if err := r.VerifyEdgeIdentitiesContext(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestOverlayContextCapabilityFailureIsExplicit prevents partial readers from claiming full discovery.
func TestOverlayContextCapabilityFailureIsExplicit(t *testing.T) {
	r, err := newFactsOverlayReader(&contextOnlyReader{}, EnrichedFactSet{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	checks := []func() error{
		func() error { _, err := r.StatsContext(ctx); return err },
		func() error { _, err := r.RepoStatsContext(ctx); return err },
		func() error { _, err := r.ProjectionRevisionContext(ctx); return err },
		func() error { _, err := r.GetNodeByQualNameContext(ctx, "absent"); return err },
		func() error { _, err := r.EdgesWithUnresolvedTargetContext(ctx); return err },
		func() error { _, err := r.EdgeIdentityRevisionsContext(ctx); return err },
		func() error { return r.VerifyEdgeIdentitiesContext(ctx) },
	}
	for i, check := range checks {
		if err := check(); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
			t.Fatalf("capability check %d = %v", i, err)
		}
	}
}
