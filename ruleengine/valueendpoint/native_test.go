package valueendpoint

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type observedContextSource struct {
	service     *queryserv.Service
	identities  []string
	truncations []toolscontract.QueryTruncation
}

// QueryGraphContext records native snapshot identity while retaining the complete public result.
func (source *observedContextSource) QueryGraphContext(ctx context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	result, err := source.service.QueryGraphContext(ctx, request)
	source.identities = append(source.identities, result.SnapshotIdentity)
	source.truncations = append(source.truncations, result.Truncation)
	return result, err
}

// TestNativeEndpointPreparation uses real persisted facts and one public Session read pass.
func TestNativeEndpointPreparation(t *testing.T) {
	graph := graph_memory.New()
	sourceTarget := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Read", QualName: "app.Read", Language: basetypes.LanguageGo, IsResolved: true}
	valueTarget := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value", QualName: "app.value", Language: basetypes.LanguageGo, IsResolved: true}
	sinkTarget := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Write", QualName: "app.Write", Language: basetypes.LanguageGo, IsResolved: true}
	tailTarget := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "tail", QualName: "app.tail", Language: basetypes.LanguageGo, IsResolved: true}
	nodes := []*basetypes.Node{
		{ID: sourceTarget.ToNodeID(), Name: "Read", QualName: "app.Read", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
		{ID: valueTarget.ToNodeID(), Name: "value", QualName: "app.value", Kind: basetypes.KindLocal, Language: basetypes.LanguageGo},
		{ID: sinkTarget.ToNodeID(), Name: "Write", QualName: "app.Write", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
		{ID: tailTarget.ToNodeID(), Name: "tail", QualName: "app.tail", Kind: basetypes.KindLocal, Language: basetypes.LanguageGo},
	}
	if err := graph.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{
		{From: nodes[0].ID, To: valueTarget.ToNodeID(), Kind: basetypes.EdgeReturnsTo, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
		{From: nodes[1].ID, To: sinkTarget.ToNodeID(), Kind: basetypes.EdgeArgOf, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaArgIndex: 1}},
		{From: nodes[1].ID, To: tailTarget.ToNodeID(), Kind: basetypes.EdgeReturnsTo, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaReturnPosition: 4}},
		{From: nodes[0].ID, To: valueTarget.ToNodeID(), Kind: basetypes.EdgeArgOf, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaArgIndex: 7}},
	}); err != nil {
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
	if err := owner.WithService(t.Context(), func(service *queryserv.Service) error {
		source := &observedContextSource{service: service}
		snapshot, err := service.SnapshotIdentity(t.Context())
		if err != nil {
			return err
		}
		rootNodes, err := service.GetNodes(t.Context(), toolscontract.NodeBatchRequest{IDs: []string{nodes[0].ID, nodes[2].ID}})
		if err != nil {
			return err
		}
		options := EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, KeepUnbound: true}
		sources, sourceDiscovery, err := ResolveSourceEndpoints(t.Context(), source, []*toolscontract.NodeInfo{&rootNodes.Nodes[0]}, nil, options)
		if err != nil {
			return err
		}
		sinks, sinkDiscovery, err := ResolveSinkEndpoints(t.Context(), source, []*toolscontract.NodeInfo{&rootNodes.Nodes[1]}, nil, options)
		if err != nil {
			return err
		}
		actual := fmt.Sprintf("%s|%s|%v|%s|%s|%v|%v|%v", sources[0].RootID, sources[0].ID, sources[0].ReturnIndexes, sinks[0].RootID, sinks[0].ID, sinks[0].ArgumentIndexes, sourceDiscovery, sinkDiscovery)
		expected := fmt.Sprintf("%s|%s|[0]|%s|%s|[1]|[]|[]", nodes[0].ID, nodes[0].ID, nodes[2].ID, nodes[2].ID)
		if actual != expected {
			t.Fatalf("bindings=%s; want=%s", actual, expected)
		}
		if got, want := fmt.Sprint(source.identities), fmt.Sprint([]string{snapshot, snapshot}); got != want {
			t.Fatalf("snapshots=%s; want=%s", got, want)
		}
		if got, want := fmt.Sprintf("%v:%v:%d|%v:%v:%d", source.truncations[0].Truncated, source.truncations[0].Reasons, source.truncations[0].Depth, source.truncations[1].Truncated, source.truncations[1].Reasons, source.truncations[1].Depth), "true:[max_depth]:1|true:[max_depth]:1"; got != want {
			t.Fatalf("native slot boundaries=%s; want=%s", got, want)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
