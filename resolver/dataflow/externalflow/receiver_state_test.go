package externalflow

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// stateTestNode creates an actual canonical local for receiver-state unit cases.
func stateTestNode(t *testing.T, name string) *basetypes.Node {
	t.Helper()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	require.NoError(t, err)
	node := &basetypes.Node{Kind: basetypes.KindLocal, Name: name, FilePath: "state.go", StartLine: 1, StartCol: 1, ScopeID: scopeID, WorkspaceID: "workspace", ProjectID: "project", RepoPrefix: "repo", Language: basetypes.LanguageGo, Meta: map[string]any{}}
	node.InitNodeID()
	return node
}

// stateTestCall selects only the exact dependency catalog identity used in production.
func stateTestCall(name, receiver string, position int) *basetypes.Edge {
	kind := basetypes.KindMethod
	if receiver == "" {
		kind = basetypes.KindFunction
	}
	arity := basetypes.ExactArity(0)
	return &basetypes.Edge{From: "owner", To: (basetypes.ToNode{NodeKind: kind, Name: name, TypeName: receiver,
		PkgName: "github.com/go-resty/resty/v2", Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID(),
		SourceFile: "state.go", Line: position, SourceCol: 1, ArgCount: &arity, TargetModuleClass: basetypes.ModuleDependency, Meta: map[string]any{}}
}

// TestDefaultReceiverState proves only fresh owned origins and rejects ambiguous or modified objects.
func TestDefaultReceiverState(t *testing.T) {
	for _, name := range []string{"fresh", "alias", "parameter", "unknown", "cycle", "multiple receivers", "multiple objects", "write", "later write", "unknown position", "foreign owner", "future origin", "unknown model", "multiple origins", "receiver state", "preserving write", "unmatched write", "void call", "later receiver call", "preserving receiver call", "unknown receiver position", "loop receiver call"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			node, alias := stateTestNode(t, "client"), stateTestNode(t, "alias")
			use := stateTestCall("R", "Client", 10)
			origin := stateTestCall("New", "", 1)
			use.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
			calls := []Invocation{{Call: origin, Results: []*basetypes.Edge{{To: node.ID, Meta: map[string]any{basetypes.MetaReturnPosition: 0}}}}}
			var writes []*basetypes.Node
			positive := name == "fresh" || name == "alias" || name == "later write" || name == "receiver state" || name == "preserving write" || name == "later receiver call" || name == "preserving receiver call"
			switch name {
			case "alias":
				use.Meta[basetypes.MetaCallReceiverValues] = []string{alias.ID}
				require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: node.ID, To: alias.ID, Kind: basetypes.EdgeValueFlow}))
			case "parameter":
				node.Kind = basetypes.KindParam
				node.InitNodeID()
				use.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
				calls[0].Results[0].To = node.ID
			case "unknown":
				calls = nil
			case "cycle":
				alias.Meta[basetypes.MetaMemoryLocation] = node.ID
				node.Meta[basetypes.MetaMemoryLocation] = alias.ID
			case "multiple receivers":
				use.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID, alias.ID}
			case "multiple objects":
				node.Meta[basetypes.MetaValuePossibleObjects] = []string{node.ID, alias.ID}
			case "foreign owner":
				origin.From = "other"
			case "future origin":
				origin.Line = 11
			case "unknown model":
				origin.TargetModuleClass = basetypes.ModuleLocalProject
			case "multiple origins":
				calls = append(calls, calls[0])
			case "receiver state":
				request := stateTestCall("R", "Client", 2)
				request.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
				calls = append(calls, Invocation{Call: request, Results: []*basetypes.Edge{{To: alias.ID, Meta: map[string]any{basetypes.MetaReturnPosition: 0}}}})
				use.Meta[basetypes.MetaCallReceiverValues] = []string{alias.ID}
			case "void call", "later receiver call", "preserving receiver call", "unknown receiver position", "loop receiver call":
				prior := stateTestCall("Close", "Client", 3)
				prior.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
				switch name {
				case "later receiver call", "loop receiver call":
					prior.Line = 11
				case "preserving receiver call":
					prior = stateTestCall("R", "Client", 3)
					prior.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
				case "unknown receiver position":
					prior.SourceCol = 0
				}
				if name == "loop receiver call" {
					prior.Meta[basetypes.MetaLoopDepth] = 1
				}
				calls = append(calls, Invocation{Call: prior})
			}
			if name == "write" || name == "later write" || name == "unknown position" || name == "preserving write" || name == "unmatched write" {
				write := stateTestNode(t, "write")
				write.StartLine = 3
				write.Meta = map[string]any{basetypes.MetaMemoryLocation: node.ID, basetypes.MetaCallerCallable: "owner", basetypes.MetaValueAccess: basetypes.ValueAccessWrite}
				if name == "later write" {
					write.StartLine = 11
				}
				if name == "unknown position" {
					write.StartCol = 0
				}
				if name == "preserving write" || name == "unmatched write" {
					write.Meta[basetypes.MetaOutputReceiver] = true
					write.Meta[basetypes.MetaCallSiteID], write.Meta[basetypes.MetaOccurrenceID] = "site", "occurrence"
					preserving := stateTestCall("R", "Client", 3)
					preserving.Meta[basetypes.MetaCallSiteID], preserving.Meta[basetypes.MetaOccurrenceID] = "site", "occurrence"
					if name == "preserving write" {
						calls = append(calls, Invocation{Call: preserving})
					}
				}
				writes = append(writes, write)
			}
			require.NoError(t, graph.AddNodeContext(t.Context(), node))
			require.NoError(t, graph.AddNodeContext(t.Context(), alias))
			pass := materializer{graph: graph, used: map[string]int{}, files: map[string][]*basetypes.Node{"state.go": writes}}
			pass.indexReceiverState(calls)
			got, err := pass.defaultReceiver(t.Context(), Invocation{Call: use})
			require.NoError(t, err)
			require.Equal(t, positive, got)
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			_, err = pass.defaultValue(ctx, use, node.ID, map[string]bool{})
			require.ErrorIs(t, err, context.Canceled)
		})
	}
}
