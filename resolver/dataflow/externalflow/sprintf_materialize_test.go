package externalflow

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestSprintfContentModelPropagatesTaintedArgumentToReturn(t *testing.T) {
	graph := graph_memory.New()
	arity := basetypes.ExactArity(2)
	target := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Sprintf", QualName: "fmt.Sprintf",
		PkgName: "fmt", Language: basetypes.LanguageGo, SystemLayer: basetypes.SystemLayerStdlib,
		ArgCount: &arity, IsResolved: true,
	}.InitToNodeID()
	call := &basetypes.Edge{
		From: "owner", To: target, Kind: basetypes.EdgeCalls,
		TargetModuleClass: basetypes.ModuleStandardLibrary, ArgCount: &arity,
		SourceFile: "main.go", Line: 10, SourceCol: 20, Meta: map[string]any{},
	}
	invocation := Invocation{
		Call: call,
		Arguments: []*basetypes.Edge{{
			From: "tainted-host", To: target, Kind: basetypes.EdgeArgOf,
			Meta: map[string]any{basetypes.MetaArgIndex: 2},
		}},
		Results: []*basetypes.Edge{{
			From: target, To: "command", Kind: basetypes.EdgeReturnsTo,
			Meta: map[string]any{basetypes.MetaReturnPosition: 0},
		}},
	}

	_, err := Materialize(context.Background(), graph, []Invocation{invocation}, Policy{
		ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	edges, err := graph_store.ReadEdgesByKindStrict(context.Background(), graph, basetypes.EdgeValueFlow)
	if err != nil {
		t.Fatal(err)
	}
	for edge := range edges {
		if edge.From == "tainted-host" && edge.To == "command" {
			return
		}
	}
	t.Fatal("fmt.Sprintf model did not materialize argument-to-return value flow")
}
