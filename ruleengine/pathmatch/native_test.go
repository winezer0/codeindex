package pathmatch

import (
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeRuleFlowQueries uses the same borrowed service for pair and reverse-neighborhood evidence.
func TestNativeRuleFlowQueries(t *testing.T) {
	graph := graph_memory.New()
	sourceTarget := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Source", QualName: "app.Source", Language: basetypes.LanguageGo, IsResolved: true}
	sinkTarget := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sink", QualName: "app.Sink", Language: basetypes.LanguageGo, IsResolved: true}
	sourceID, sinkID := sourceTarget.ToNodeID(), sinkTarget.ToNodeID()
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: sourceID, Name: "Source", QualName: "app.Source", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
		{ID: sinkID, Name: "Sink", QualName: "app.Sink", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
	}, []*basetypes.Edge{{From: sourceID, To: sinkTarget.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}); err != nil {
		t.Fatal(err)
	}
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Source: graph})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	err = owner.WithService(t.Context(), func(service *queryserv.Service) error {
		identity, err := service.SnapshotIdentity(t.Context())
		if err != nil {
			return err
		}
		current := &rule.Rule{Mode: rule.ModeCF}
		pair, err := QueryPair(t.Context(), service, PairRequest{Rule: current, Sources: []Endpoint{testEndpoint(sourceID, nil, nil)}, Sinks: []Endpoint{testEndpoint(sinkID, nil, nil)}})
		if err != nil {
			return err
		}
		if pair.SnapshotIdentity != identity || len(pair.Paths) != 1 || len(pair.Pairs) != 1 || pair.EndpointsIncomplete {
			t.Fatalf("pair=%#v", pair)
		}
		if got, want := fmt.Sprintf("%s|%s|%s|%v", pair.Profile, pair.Pairs[0].State, pair.Paths[0].Edges[0].Kind, pair.Paths[0].NodeIDs), fmt.Sprintf("call|found|calls|[%s %s]", sourceID, sinkID); got != want {
			t.Fatalf("pair=%s; want=%s", got, want)
		}
		neighbors, err := QueryNeighborhood(t.Context(), service, NeighborhoodRequest{Rule: current, Endpoints: []Endpoint{testEndpoint(sinkID, nil, nil)}})
		if err != nil {
			return err
		}
		if neighbors.SnapshotIdentity != identity || len(neighbors.Paths) != 1 || len(neighbors.Roots) != 1 || neighbors.EndpointsIncomplete {
			t.Fatalf("neighborhood=%#v", neighbors)
		}
		if got, want := fmt.Sprintf("%s|%s|%s|%v", neighbors.Profile, neighbors.Direction, neighbors.Roots[0].State, neighbors.Paths[0].NodeIDs), fmt.Sprintf("call|reverse|found|[%s %s]", sourceID, sinkID); got != want {
			t.Fatalf("neighborhood=%s; want=%s", got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
