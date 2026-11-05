package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestRequiredOrigins uses actual result facts and retains fallback for missing or conflicting evidence.
func TestRequiredOrigins(t *testing.T) {
	for _, name := range []string{"valid", "named set", "alternative", "missing alternative", "alternative scope error", "inline", "unmarked inline", "foreign inline", "own fallback", "other fallback", "missing origin", "multiple origins", "foreign owner", "foreign file", "future", "same position", "unknown position", "missing occurrence", "wrong result site", "wrong result source", "wrong result slot", "not actual result", "wrong package", "wrong receiver", "wrong arity", "local callable", "assignment", "parameter", "alias", "foreign scope", "scope error", "budget error", "canceled", "default unknown", "nested missing", "depth"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			node := stateTestNode(t, "response")
			use, producer := stateTestCall("Body", "Response", 10), stateTestCall("Receive", "Client", 2)
			use.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
			producer.Meta[basetypes.MetaCallSiteID], producer.Meta[basetypes.MetaOccurrenceID] = "receive.site", "receive.occurrence"
			result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: producer.To, To: node.ID, SourceFile: producer.SourceFile, Meta: map[string]any{basetypes.MetaReturnsToCall: true, basetypes.MetaReturnPosition: 0, basetypes.MetaCallSiteID: "receive.site", basetypes.MetaOccurrenceID: "receive.occurrence"}}
			origin := Invocation{Call: producer, Results: []*basetypes.Edge{result}}
			zero := 0
			condition := basetypes.ContentOrigin{Port: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}, Package: "github.com/go-resty/resty/v2", Receiver: "Client", Name: "Receive", Arity: &zero}
			calls := []Invocation{origin}
			sentinel := errors.New("origin authority unavailable")
			policy := Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }}
			ctx := t.Context()
			depth := 1
			var arguments []*basetypes.Edge
			switch name {
			case "named set":
				condition.Name, condition.Names = "", []string{"Other", "Receive"}
			case "alternative", "missing alternative", "alternative scope error":
				other := condition
				other.Name = "Other"
				if name == "missing alternative" {
					condition = other
				}
				condition = basetypes.ContentOrigin{AnyOf: []basetypes.ContentOrigin{other, condition}}
				if name == "alternative scope error" {
					policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
				}
			case "inline", "unmarked inline", "foreign inline":
				producer.Line = use.Line + 1
				condition.Port = basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Position: 1}
				use.Meta[basetypes.MetaCallSiteID], use.Meta[basetypes.MetaOccurrenceID] = "use.site", "use.occurrence"
				argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: node.ID, To: use.To, SourceFile: use.SourceFile, Line: use.Line, SourceCol: use.SourceCol, Meta: map[string]any{basetypes.MetaArgIndex: 1, basetypes.MetaInlineCallResult: true, basetypes.MetaCallerCallable: use.From, basetypes.MetaCallSiteID: "use.site", basetypes.MetaOccurrenceID: "use.occurrence"}}
				if name == "unmarked inline" {
					delete(argument.Meta, basetypes.MetaInlineCallResult)
				}
				if name == "foreign inline" {
					argument.Meta[basetypes.MetaOccurrenceID] = "foreign"
				}
				arguments = []*basetypes.Edge{argument}
			case "missing origin":
				calls = nil
			case "multiple origins":
				calls = append(calls, origin)
			case "foreign owner":
				producer.From = "foreign"
			case "foreign file":
				producer.SourceFile = "foreign.go"
			case "future":
				producer.Line = 11
			case "same position":
				producer.Line = use.Line
			case "unknown position":
				use.SourceCol = 0
			case "missing occurrence":
				delete(producer.Meta, basetypes.MetaOccurrenceID)
			case "wrong result site":
				result.Meta[basetypes.MetaCallSiteID] = "other"
			case "wrong result source":
				result.From = "other"
			case "wrong result slot":
				result.Meta[basetypes.MetaReturnPosition] = 1
			case "not actual result":
				delete(result.Meta, basetypes.MetaReturnsToCall)
			case "wrong package":
				condition.Package = "example.http"
			case "wrong receiver":
				condition.Receiver = "OtherClient"
			case "wrong arity":
				arity := basetypes.ExactArity(1)
				producer.ArgCount = &arity
			case "local callable":
				producer.TargetModuleClass = basetypes.ModuleLocalProject
			case "assignment":
				require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "other", To: node.ID, Kind: basetypes.EdgeValueFlow}))
			case "own fallback", "other fallback":
				dependency := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: "input", To: node.ID, SourceFile: producer.SourceFile, Line: producer.Line, SourceCol: producer.SourceCol, Meta: map[string]any{basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueCall, basetypes.MetaCallerCallable: producer.From, basetypes.MetaCallSiteID: "receive.site", basetypes.MetaOccurrenceID: "receive.occurrence", basetypes.MetaReturnPosition: 0}}
				if name == "other fallback" {
					dependency.Meta[basetypes.MetaOccurrenceID] = "other"
				}
				require.NoError(t, graph.AddEdgeContext(ctx, dependency))
			case "parameter":
				node.Kind = basetypes.KindParam
				node.InitNodeID()
				result.To = node.ID
				use.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
			case "alias":
				node.Meta[basetypes.MetaMemoryLocation] = "other"
			case "foreign scope":
				policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, nil }
			case "scope error":
				policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
			case "budget error":
				policy.Admit = func(string) error { return sentinel }
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "default unknown":
				condition.RequiresDefaultReceiver = true
			case "nested missing":
				condition.Inputs = []basetypes.ContentOrigin{condition}
			case "depth":
				depth = basetypes.MaxContentOriginDepth + 1
			}
			require.NoError(t, graph.AddNodeContext(t.Context(), node))
			pass := materializer{graph: graph, policy: policy, used: map[string]int{}, files: map[string][]*basetypes.Node{use.SourceFile: {}}}
			pass.indexReceiverState(calls)
			known, err := pass.requiredOrigins(ctx, Invocation{Call: use, Arguments: arguments}, []basetypes.ContentOrigin{condition}, depth)
			require.Equal(t, name == "valid" || name == "named set" || name == "alternative" || name == "inline" || name == "own fallback", known)
			switch name {
			case "scope error", "budget error", "alternative scope error":
				require.ErrorIs(t, err, sentinel)
			case "canceled":
				require.ErrorIs(t, err, context.Canceled)
			default:
				require.NoError(t, err)
			}
		})
	}
}
