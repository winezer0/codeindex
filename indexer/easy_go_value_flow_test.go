package indexer_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestEasyGoReturnCallArgumentsReachCommand verifies cross-file return-call
// arguments are materialized onto concrete callee parameter nodes.
func TestEasyGoReturnCallArgumentsReachCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file easy/go indexing in short mode")
	}
	idx, graph := NewIndexerForTest(t, indexer.DefaultConfig())
	t.Cleanup(func() { _ = idx.Close() })
	if _, err := idx.IndexCtx(t.Context(), filepath.Join(vulnDemoRoot, "easy", "go")); err != nil {
		t.Fatal(err)
	}

	nodes := graph_testutil.AllNodes(t, context.Background(), graph)
	mainChild := exactGoNode(t, nodes, basetypes.KindParam, "main.cmd", "func_call.go", 9)
	mainInterface := exactGoNode(t, nodes, basetypes.KindParam, "main.cmd", "func_call.go", 14)
	child := exactGoNode(t, nodes, basetypes.KindParam, "common.cmd", "common/vuln_child.go", 7)
	implementation := exactGoNode(t, nodes, basetypes.KindParam, "cmd_exec.cmd", "cmd_exec/interface_impl.go", 9)
	parent := exactGoNode(t, nodes, basetypes.KindParam, "common.cmd", "common/vuln_parent.go", 9)
	command := exactGoNode(t, nodes, basetypes.KindFunction, "os/exec.Command", "", 0)
	wrapper := exactGoNode(t, nodes, basetypes.KindFunction, "main.RunByInterface", "func_call.go", 14)
	implementationMethod := exactGoNode(t, nodes, basetypes.KindMethod, "cmd_exec.InterfaceImpl.Run", "cmd_exec/interface_impl.go", 9)
	interfaceMethod := exactGoNode(t, nodes, basetypes.KindMethod, "iface.VulnRunner.Run", "iface/vuln_runner.go", 4)

	assertArgumentBinding(t, graph, mainChild.ID, child.ID, 1)
	assertArgumentBinding(t, graph, child.ID, parent.ID, 1)
	assertArgumentBinding(t, graph, mainInterface.ID, implementation.ID, 1)
	assertArgumentBinding(t, graph, implementation.ID, parent.ID, 1)
	assertArgumentBinding(t, graph, parent.ID, command.ID, 3)
	concreteCall, abstractCall := false, false
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, wrapper.ID) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "func_call.go" || edge.Line != 16 || edge.SourceCol != 9 {
			continue
		}
		concreteCall = concreteCall || edge.To == implementationMethod.ID
		abstractCall = abstractCall || edge.To == interfaceMethod.ID
	}
	if !concreteCall || abstractCall {
		t.Fatalf("exact receiver call should retain only its concrete dispatch target: concrete=%t abstract=%t", concreteCall, abstractCall)
	}
}

// TestEasyGoSemanticIndexRemovesStaleInterfaceDispatch verifies the complete
// index pipeline removes an abstract call edge added during semantic enrichment.
func TestEasyGoSemanticIndexRemovesStaleInterfaceDispatch(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping semantic easy/go indexing in short mode")
	}
	config := indexer.DefaultConfig()
	config.EnableLSP = false
	config.EnableSCIP = false
	config.CrashIsolation = false
	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(config.ParserOptions)
	idx, err := indexer.New(graph, registry, config, nil)
	if err != nil {
		t.Fatalf("create semantic indexer: %v", err)
	}
	t.Cleanup(func() { _ = idx.Close() })
	fixture := filepath.Join(vulnDemoRoot, "easy", "go")
	if _, err := idx.IndexCtx(t.Context(), fixture); err != nil {
		t.Fatalf("IndexCtx failed: %v", err)
	}

	nodes := graph_testutil.AllNodes(t, context.Background(), graph)
	wrapper := exactGoNode(t, nodes, basetypes.KindFunction, "main.RunByInterface", "func_call.go", 14)
	implementationMethod := exactGoNode(t, nodes, basetypes.KindMethod, "cmd_exec.InterfaceImpl.Run", "cmd_exec/interface_impl.go", 9)
	interfaceMethod := exactGoNode(t, nodes, basetypes.KindMethod, "iface.VulnRunner.Run", "iface/vuln_runner.go", 4)
	concreteCall, abstractCall := false, false
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, wrapper.ID) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "func_call.go" || edge.Line != 16 || edge.SourceCol != 9 {
			continue
		}
		concreteCall = concreteCall || edge.To == implementationMethod.ID
		abstractCall = abstractCall || edge.To == interfaceMethod.ID
	}
	if !concreteCall || abstractCall {
		t.Fatalf("semantic-enriched exact receiver call should retain only its concrete target: concrete=%t abstract=%t", concreteCall, abstractCall)
	}
}

func exactGoNode(t *testing.T, nodes []*basetypes.Node, kind basetypes.NodeKind, qualName, filePath string, line int) *basetypes.Node {
	t.Helper()
	for _, node := range nodes {
		if node != nil && node.Kind == kind && node.QualName == qualName && filepath.ToSlash(node.FilePath) == filePath && node.StartLine == line {
			return node
		}
	}
	t.Fatalf("missing %s node %s at %s:%d", kind, qualName, filePath, line)
	return nil
}

func assertArgumentBinding(t *testing.T, graph graph_store.Store, from, to string, argumentIndex int) {
	t.Helper()
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, from) {
		if edge == nil {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if edge.Kind != basetypes.EdgeArgOf || edge.To != to || !fact.HasArgIndex || fact.ArgIndex != argumentIndex {
			continue
		}
		if fact.CallSiteID == "" {
			t.Fatalf("argument binding %s -> %s has no call-site identity", from, to)
		}
		return
	}
	t.Fatalf("missing arg_of(%d) %s -> %s", argumentIndex, from, to)
}
