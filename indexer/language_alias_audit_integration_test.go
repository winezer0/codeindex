package indexer_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestLanguageImportAliasContractsSurviveIndexing(t *testing.T) {
	t.Run("csharp namespace alias scope", func(t *testing.T) {
		graph, _, _ := IndexVulnDemoFixture(t, "import-alias-audit/csharp", DefaultConfig())
		ids := map[string]string{}
		for _, node := range testutil.AllNodes(t, t.Context(), graph) {
			if filepath.Base(node.FilePath) == "ScopedAlias.cs" && node.Kind == basetypes.KindMethod {
				ids[node.Name] = node.ID
			}
		}
		if ids["CallFirst"] == "" || ids["CallSecond"] == "" {
			t.Fatalf("caller methods missing: %#v", ids)
		}
		calls := map[string]*basetypes.Edge{}
		for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
			if edge.Kind == basetypes.EdgeCalls && (edge.From == ids["CallFirst"] || edge.From == ids["CallSecond"]) {
				calls[edge.From] = edge
			}
			if edge.Kind == basetypes.EdgeCalls && edge.From == ids["CallShadow"] {
				if edge.Meta[basetypes.MetaImportPath] != nil || edge.Meta[basetypes.MetaImportLocalName] != "" {
					t.Fatalf("parameter shadow resolved through import alias: %+v", edge)
				}
			}
		}
		if calls[ids["CallFirst"]] == nil || calls[ids["CallFirst"]].Meta[basetypes.MetaReceiverType] != "Worker" {
			t.Fatalf("declaring namespace alias call=%+v", calls[ids["CallFirst"]])
		}
		if calls[ids["CallSecond"]] != nil && calls[ids["CallSecond"]].Meta[basetypes.MetaReceiverType] == "Worker" {
			t.Fatalf("namespace alias leaked after indexing: %+v", calls[ids["CallSecond"]])
		}
	})

	t.Run("kotlin uppercase local callable", func(t *testing.T) {
		graph, _, _ := IndexVulnDemoFixture(t, "import-alias-audit/kotlin", DefaultConfig())
		var callerID string
		for _, node := range testutil.AllNodes(t, t.Context(), graph) {
			if filepath.Base(node.FilePath) == "CallableAlias.kt" && node.Kind == basetypes.KindFunction && node.Name == "caller" {
				callerID = node.ID
			}
		}
		if callerID == "" {
			t.Fatal("Kotlin caller missing")
		}
		callFound := false
		for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
			if edge.From != callerID || edge.Line != 4 {
				continue
			}
			if edge.Kind == basetypes.EdgeCalls {
				callFound = true
			}
			if edge.Kind == basetypes.EdgeInstantiates {
				t.Fatalf("local callable persisted as instantiation: %+v", edge)
			}
		}
		if !callFound {
			t.Fatal("Kotlin local callable call missing after indexing")
		}
	})

	t.Run("java static import path", func(t *testing.T) {
		graph, _, _ := IndexVulnDemoFixture(t, "import-alias-audit/java", DefaultConfig())
		var file *basetypes.Node
		var callerID string
		for _, node := range testutil.AllNodes(t, t.Context(), graph) {
			if filepath.Base(node.FilePath) != "StaticImport.java" {
				continue
			}
			if node.Kind == basetypes.KindFile {
				file = node
			}
			if node.Kind == basetypes.KindMethod && node.Name == "invoke" {
				callerID = node.ID
			}
		}
		if file == nil || callerID == "" {
			t.Fatalf("file=%v caller=%q", file, callerID)
		}
		reader, ok := any(graph).(graph_store.ScopedImportBindingReader)
		if !ok {
			t.Fatal("graph does not expose scoped import bindings")
		}
		bindings, err := reader.ListImportBindingsInScopeContext(context.Background(), scope.CodeScope{
			WorkspaceID: file.WorkspaceID, RepoPrefix: file.RepoPrefix, ProjectID: file.ProjectID, ScopeID: file.ScopeID,
		}, file.FilePath)
		if err != nil {
			t.Fatal(err)
		}
		bindingFound := false
		for _, binding := range bindings {
			if binding.BindingKind == basetypes.ImportBindingKindStaticMember && binding.LocalName == "run" && binding.ImportPath == "com/example/Utility/run" {
				bindingFound = true
			}
		}
		if !bindingFound {
			t.Fatalf("static import binding path incorrect: %+v", bindings)
		}
		for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
			target := basetypes.ToNodeFromID(edge.To)
			if edge.Kind == basetypes.EdgeCalls && edge.From == callerID && edge.Line == 4 && (target.Method == "run" || target.Name == "run") {
				return
			}
		}
		var summaries []string
		for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
			target := basetypes.ToNodeFromID(edge.To)
			summaries = append(summaries, fmt.Sprintf("kind=%s from=%s line=%d target=%+v", edge.Kind, edge.From, edge.Line, target))
		}
		t.Fatalf("static-imported bare call missing after indexing; edges=%v", summaries)
	})
}
