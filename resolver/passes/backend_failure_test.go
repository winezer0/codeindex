package passes

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

type passBackendFailure struct {
	graph_store.ContextGraphWriter
	operation string
	err       error
}

// AddNodeContext fails canonical target materialization without hiding a partial pass.
func (g passBackendFailure) AddNodeContext(ctx context.Context, node *basetypes.Node) error {
	if g.operation == "write node" {
		return g.err
	}
	return g.ContextGraphWriter.AddNodeContext(ctx, node)
}

// AllNodesContext fails a relationship snapshot before inference can publish facts.
func (g passBackendFailure) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if g.operation == "nodes" {
		return nil, g.err
	}
	return g.ContextGraphWriter.AllNodesContext(ctx)
}

// AllEdgesContext fails edge snapshot loading independently of node reads.
func (g passBackendFailure) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if g.operation == "edges" {
		return nil, g.err
	}
	return g.ContextGraphWriter.AllEdgesContext(ctx)
}

// NodesByKindContext injects a failed typed node read at the public pass boundary.
func (g passBackendFailure) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	if g.operation == "kind nodes" || g.operation == "local nodes" && kind == basetypes.KindLocal {
		return nil, g.err
	}
	return g.ContextGraphWriter.NodesByKindContext(ctx, kind)
}

// GetFileNodesContext fails file attribution before the visitor can inspect incomplete facts.
func (g passBackendFailure) GetFileNodesContext(ctx context.Context, file string) ([]*basetypes.Node, error) {
	if g.operation == "file" {
		return nil, g.err
	}
	return g.ContextGraphWriter.GetFileNodesContext(ctx, file)
}

// EdgesByKindContext injects a failed typed relation read rather than an empty graph.
func (g passBackendFailure) EdgesByKindContext(ctx context.Context, kind basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	if g.operation == "kind edges" {
		return nil, g.err
	}
	return g.ContextGraphWriter.EdgesByKindContext(ctx, kind)
}

// GetNodeContext fails owner and target reads after the initial edge snapshot succeeds.
func (g passBackendFailure) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if g.operation == "node" {
		return nil, g.err
	}
	return g.ContextGraphWriter.GetNodeContext(ctx, id)
}

// GetOutEdgesContext fails structural owner lookup for local references.
func (g passBackendFailure) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	if g.operation == "outgoing" {
		return nil, g.err
	}
	return g.ContextGraphWriter.GetOutEdgesContext(ctx, id)
}

// ReindexEdgesContext rejects an attempted rewrite after candidates have been selected.
func (g passBackendFailure) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if g.operation == "rewrite" {
		return g.err
	}
	return g.ContextGraphWriter.ReindexEdgesContext(ctx, batch)
}

// PersistEdgeAttributesContext prevents lost provenance from appearing as success.
func (g passBackendFailure) PersistEdgeAttributesContext(ctx context.Context, edge *basetypes.Edge) error {
	if g.operation == "attributes" {
		return g.err
	}
	return g.ContextGraphWriter.PersistEdgeAttributesContext(ctx, edge)
}

// TestPassBackendFailuresRemainErrors distinguishes failed reads from a successful empty pass.
func TestPassBackendFailuresRemainErrors(t *testing.T) {
	for _, tc := range []struct {
		name, operation string
		run             func(context.Context, graph_store.ContextGraphWriter) (int, error)
	}{
		{"Go builtin snapshot", "edges", ResolveBuiltins}, {"language builtin snapshot", "kind edges", ResolveLanguageBuiltins},
		{"external calls", "kind edges", SynthesizeExternalCalls}, {"external provenance", "edges", NormalizeExternalCallProvenance},
		{"bare locals", "kind nodes", BindBareNameScopeRefs}, {"receiver nodes", "kind nodes", ResolveMethodCallRebind},
		{"implements nodes", "nodes", InferImplements}, {"implements edges", "edges", InferImplements},
		{"dynamic calls", "kind edges", ResolveSpeculativeDispatch}, {"dynamic types", "nodes", ResolveSpeculativeDispatch},
		{"guard files", "kind nodes", GuardCrossPackageCalls}, {"attribution edges", "edges", RunFileAttributionPasses},
		{"attribution locals", "local nodes", RunFileAttributionPasses},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sentinel := errors.New("backend unavailable")
			count, err := tc.run(t.Context(), passBackendFailure{ContextGraphWriter: graph_memory.New(), operation: tc.operation, err: sentinel})
			require.Zero(t, count)
			require.ErrorIs(t, err, sentinel)
		})
	}
}

// TestFileAttributionDoesNotVisitFailedReads checks file and adjacency failures separately.
func TestFileAttributionDoesNotVisitFailedReads(t *testing.T) {
	for _, mode := range []string{"file", "outgoing"} {
		t.Run(mode, func(t *testing.T) {
			graph := graph_memory.New()
			node := &basetypes.Node{Name: "owner", Kind: basetypes.KindFunction, FilePath: "service.go"}
			node.InitNodeID()
			require.NoError(t, graph.AddNodeContext(t.Context(), node))
			sentinel := errors.New("file facts unavailable")
			err := WalkFileUnresolvedEdges(t.Context(), passBackendFailure{ContextGraphWriter: graph, operation: mode, err: sentinel}, node.FilePath, func(*basetypes.Edge, string) bool { t.Fatal("visitor received incomplete facts"); return false })
			require.ErrorIs(t, err, sentinel)
		})
	}
}

// TestBuiltinAndScopeWritesPropagateFailure checks late owner reads and actual rewrite failures.
func TestBuiltinAndScopeWritesPropagateFailure(t *testing.T) {
	for _, name := range []string{"Go owner", "language owner", "local owner", "local rewrite"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			owner := &basetypes.Node{Name: "owner", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, FilePath: "service.go"}
			owner.InitNodeID()
			local := &basetypes.Node{Name: "value", Kind: basetypes.KindLocal, Language: basetypes.LanguageGo, FilePath: "service.go", StartLine: 1}
			local.InitNodeID()
			for _, node := range []*basetypes.Node{owner, local} {
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: local.ID, To: owner.ID, Kind: basetypes.EdgeMemberOf}))
			target := basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction}
			kind := basetypes.EdgeCalls
			if name == "local owner" || name == "local rewrite" {
				target.Name, target.NodeKind, kind = "value", basetypes.KindLocal, basetypes.EdgeReads
			}
			arity := basetypes.ExactArity(1)
			require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: owner.ID, To: target.InitToNodeID(), Kind: kind, ArgCount: &arity, SourceFile: owner.FilePath, Line: 2}))
			sentinel := errors.New("late backend unavailable")
			failed := passBackendFailure{ContextGraphWriter: graph, operation: "node", err: sentinel}
			var err error
			switch name {
			case "Go owner":
				_, _, err = ResolveBuiltinsWithFilter(t.Context(), failed, nil)
			case "language owner":
				_, _, err = ResolveLanguageBuiltinsWithFilter(t.Context(), failed, nil)
			case "local owner":
				failed.operation = "outgoing"
				_, err = BindBareNameScopeRefs(t.Context(), failed)
			case "local rewrite":
				failed.operation = "rewrite"
				_, err = BindBareNameScopeRefs(t.Context(), failed)
			}
			require.ErrorIs(t, err, sentinel)
		})
	}
}

// TestTargetMaterializationFailuresReachPublicPasses rejects failed target writes in standalone and composed passes.
func TestTargetMaterializationFailuresReachPublicPasses(t *testing.T) {
	for _, name := range []string{"Go", "language", "external", "composed builtin", "composed external"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			owner := &basetypes.Node{Name: "owner", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, FilePath: "service.go"}
			owner.InitNodeID()
			require.NoError(t, graph.AddNodeContext(t.Context(), owner))
			target := basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageGo}
			if name == "external" || name == "composed external" {
				target.Name, target.PkgName = "Get", "net/http"
			}
			call := &basetypes.Edge{From: owner.ID, To: target.InitToNodeID(), Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary, SourceFile: owner.FilePath, Line: 1, SourceCol: 1, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}
			require.NoError(t, graph.AddEdgeContext(t.Context(), call))
			sentinel := errors.New("target write unavailable")
			failed := passBackendFailure{ContextGraphWriter: graph, operation: "write node", err: sentinel}
			var err error
			switch name {
			case "Go":
				_, err = ResolveBuiltins(t.Context(), failed)
			case "language":
				_, err = ResolveLanguageBuiltins(t.Context(), failed)
			case "external":
				_, err = SynthesizeExternalCalls(t.Context(), failed)
			default:
				_, err = RunFileAttributionPasses(t.Context(), failed)
			}
			require.ErrorIs(t, err, sentinel)
		})
	}
}

// TestDynamicEvidencePersistenceFailures keeps unknown, shadowed and truncated decisions from reporting success.
func TestDynamicEvidencePersistenceFailures(t *testing.T) {
	for _, name := range []string{"unknown", "shadowed", "candidate", "truncated"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			caller := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
			caller.InitNodeID()
			require.NoError(t, graph.AddNodeContext(t.Context(), caller))
			call := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "Run", NodeKind: basetypes.KindMethod, Language: basetypes.LanguageGo}).InitToNodeID(), Kind: basetypes.EdgeCalls, Meta: map[string]any{}}
			fact := basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "Run", KeyKind: basetypes.DynamicKeyLiteral}
			if name == "unknown" {
				fact.KeyKind = basetypes.DynamicKeyUnknown
			}
			if name == "shadowed" {
				call.Meta[basetypes.MetaImportShadowed] = true
			}
			count := 1
			if name == "truncated" {
				count = maxDynamicCandidates + 1
			}
			for i := 0; i < count; i++ {
				node := &basetypes.Node{Name: "Run", Kind: basetypes.KindMethod, TypeName: "Worker" + strconv.Itoa(i), Language: basetypes.LanguageGo}
				node.InitNodeID()
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			dynamicdispatch.StampFact(call, fact)
			require.NoError(t, graph.AddEdgeContext(t.Context(), call))
			sentinel := errors.New("evidence persistence unavailable")
			changed, err := ResolveSpeculativeDispatch(t.Context(), passBackendFailure{ContextGraphWriter: graph, operation: "attributes", err: sentinel})
			require.ErrorIs(t, err, sentinel)
			require.Zero(t, changed)
		})
	}
}
