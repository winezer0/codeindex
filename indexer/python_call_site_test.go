package indexer_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// assertPythonCallSiteFacts verifies parameter ownership and call-result targets after indexing.
func assertPythonCallSiteFacts(t *testing.T, store graph_store.Store, full bool) {
	t.Helper()
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	params := map[string]string{}
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeParamOf {
			params[edge.From] = edge.To
		}
	}
	var args, returns, calls []string
	for _, edge := range edges {
		if edge.SourceFile != "call_sites.py" || (edge.Line != 5 && edge.Line != 6) {
			continue
		}
		source, target := basetypes.ToNodeFromID(edge.From), basetypes.ToNodeFromID(edge.To)
		switch edge.Kind {
		case basetypes.EdgeCalls:
			if !target.IsResolved || source.Name != "run_sites" {
				t.Errorf("wrong call: %+v", edge)
			}
			calls = append(calls, fmt.Sprintf("%d:%d:%s", edge.Line, edge.SourceCol, target.Name))
		case basetypes.EdgeArgOf:
			if target.NodeKind != basetypes.KindParam || edge.Meta[basetypes.MetaArgIndex] != 1 {
				t.Errorf("wrong parameter: %+v", edge)
			}
			args = append(args, fmt.Sprintf("%d:%d:%s:%s", edge.Line, edge.SourceCol, source.Name, basetypes.ToNodeFromID(params[edge.To]).Name))
		case basetypes.EdgeReturnsTo:
			if !source.IsResolved || target.NodeKind != basetypes.KindLocal {
				t.Errorf("wrong return: %+v", edge)
			}
			returns = append(returns, fmt.Sprintf("%d:%d:%s:%s", edge.Line, edge.SourceCol, source.Name, target.Name))
		}
	}
	wantArgs := []string{"5:9:x:transform", "6:15:x:inner"}
	wantReturns := []string{"5:9:transform:a", "5:27:transform:b", "6:9:outer:c"}
	if full {
		wantArgs = append(wantArgs, "5:27:y:transform", "5:27:1:transform", "6:9:$call_result@175:183:outer")
		wantReturns = append(wantReturns, "6:15:inner:$call_result@175:183")
	}
	for label, pair := range map[string][2][]string{
		"args":    {args, wantArgs},
		"returns": {returns, wantReturns},
		"calls":   {calls, {"5:9:transform", "5:27:transform", "6:9:outer", "6:15:inner"}},
	} {
		slices.Sort(pair[0])
		slices.Sort(pair[1])
		if !slices.Equal(pair[0], pair[1]) {
			t.Errorf("%s=%v want=%v", label, pair[0], pair[1])
		}
	}
}
