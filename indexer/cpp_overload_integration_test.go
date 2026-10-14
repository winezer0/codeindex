package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCppOverloadEvidenceSurvivesIndexing checks that Phase 1-3 preserves arity evidence.
func TestCppOverloadEvidenceSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	ambiguousOwner, uniqueOwner, uniqueTarget := "", "", ""
	params := map[string]bool{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "Overloads.cpp" {
			continue
		}
		switch {
		case node.Kind == basetypes.KindFunction && node.Name == "runAmbiguous":
			ambiguousOwner = node.ID
		case node.Kind == basetypes.KindFunction && node.Name == "runUnique":
			uniqueOwner = node.ID
		case node.Kind == basetypes.KindMethod && node.Name == "convert" && node.TypeName == "UniqueArityBox" && node.ArgCount != nil && node.ArgCount.Contains(1):
			uniqueTarget = node.ID
		}
	}
	if ambiguousOwner == "" || uniqueOwner == "" || uniqueTarget == "" {
		t.Fatalf("ambiguousOwner=%q uniqueOwner=%q uniqueTarget=%q", ambiguousOwner, uniqueOwner, uniqueTarget)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeParamOf && edge.To == uniqueTarget {
			params[edge.From] = true
		}
	}
	ambiguous, uniqueCall, uniqueArgument, uniqueResult := false, false, false, false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "Overloads.cpp" {
			continue
		}
		switch {
		case edge.Kind == basetypes.EdgeCalls && edge.From == ambiguousOwner && edge.Line == 8:
			ambiguous = true
			if !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("ambiguous call resolved to %q", edge.To)
			}
		case edge.Kind == basetypes.EdgeCalls && edge.From == uniqueOwner && edge.Line == 18:
			uniqueCall = edge.To == uniqueTarget
		case edge.Kind == basetypes.EdgeArgOf && edge.Line == 18 && (edge.To == uniqueTarget || params[edge.To]):
			uniqueArgument = true
		case edge.Kind == basetypes.EdgeReturnsTo && edge.Line == 18 && edge.From == uniqueTarget && basetypes.ToNodeFromID(edge.To).Name == "output":
			uniqueResult = true
		}
	}
	if !ambiguous || !uniqueCall || !uniqueArgument || !uniqueResult {
		t.Fatalf("ambiguous=%v uniqueCall=%v uniqueArgument=%v uniqueResult=%v", ambiguous, uniqueCall, uniqueArgument, uniqueResult)
	}
}

// TestCppQualifiedReceiverSurvivesIndexing checks namespace-qualified local receiver evidence.
func TestCppQualifiedReceiverSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	owner, method := "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "QualifiedReceiver.cpp" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "runQualified" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "ping" {
			method = node.ID
		}
	}
	if owner == "" || method == "" {
		t.Fatalf("owner=%q method=%q", owner, method)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "QualifiedReceiver.cpp" || edge.Kind != basetypes.EdgeCalls || edge.From != owner || edge.Line != 10 {
			continue
		}
		if edge.To != method || edge.Meta[basetypes.MetaReceiverType] != "api::Client" {
			t.Fatalf("qualified call=%#v, want target=%q receiver=api::Client", edge, method)
		}
		return
	}
	t.Fatal("missing indexed qualified receiver call")
}

// TestCppQualifiedFieldSurvivesIndexing checks a namespace-qualified field receiver.
func TestCppQualifiedFieldSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	owner, field := "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "QualifiedReceiver.cpp" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "readQualified" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "value" {
			field = node.ID
		}
	}
	if owner == "" || field == "" {
		t.Fatalf("owner=%q field=%q", owner, field)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "QualifiedReceiver.cpp" || edge.Kind != basetypes.EdgeReads || edge.From != owner || edge.Line != 14 {
			continue
		}
		if edge.To != field || edge.Meta[basetypes.MetaReceiverType] != "api::Client" {
			t.Fatalf("qualified field read=%#v, want field=%q receiver=api::Client", edge, field)
		}
		return
	}
	t.Fatal("missing indexed qualified field read")
}

// TestCppQualifiedNamespaceCollisionSurvivesIndexing checks same named types remain distinct.
func TestCppQualifiedNamespaceCollisionSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	owner, target := "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "QualifiedReceiver.cpp" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "runOther" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "ping" && node.PkgName == "other" {
			target = node.ID
		}
	}
	if owner == "" || target == "" {
		t.Fatalf("owner=%q target=%q", owner, target)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "QualifiedReceiver.cpp" && edge.Kind == basetypes.EdgeCalls && edge.From == owner && edge.Line == 25 {
			if edge.To != target || edge.Meta[basetypes.MetaReceiverType] != "other::Client" {
				t.Fatalf("qualified collision=%#v, want target=%q", edge, target)
			}
			return
		}
	}
	t.Fatal("missing indexed other::Client.ping call")
}
