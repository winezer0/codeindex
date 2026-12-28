package indexer_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaStringCatalogCallBoundaries keeps unsupported calls out of confirmed callee results.
func TestJavaStringCatalogCallBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, prefix, receiver, call, method string }{
		{"substring no arguments", "", "String", "value.substring()", "substring"},
		{"substring too many arguments", "", "String", "value.substring(0, 1, 2)", "substring"},
		{"length with argument", "", "String", "value.length(1)", "length"},
		{"charAt no arguments", "", "String", "value.charAt()", "charAt"},
		{"charAt too many arguments", "", "String", "value.charAt(0, 1)", "charAt"},
		{"vendor substring", "import vendor.String;", "String", "value.substring(1)", "substring"},
		{"unknown length", "", "Unknown", "value.length()", "length"},
		{"local String missing member", "class String {}", "String", "value.charAt(0)", "charAt"},
		{"builder invalid arity", "", "StringBuilder", "value.length(1)", "length"},
		{"vendor builder", "import vendor.StringBuilder;", "StringBuilder", "value.length()", "length"},
		{"local builder missing member", "class StringBuilder {}", "StringBuilder", "value.length()", "length"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase = false
			cfg.EnableStdlibCallableFallback = false
			source := fmt.Sprintf("%s\nclass Service { Object inspect(%s value) { return %s; } }", tc.prefix, tc.receiver, tc.call)
			graph, _, _ := IndexFixture(t, NewRepoFixture().AddFile("Service.java", source), cfg)
			service, err := queryserv.NewService(graph)
			require.NoError(t, err)
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "inspect", Depth: 1})
			require.NoError(t, err)
			require.Empty(t, result.Nodes)
			require.Empty(t, result.Edges)
			require.Len(t, result.Boundaries, 1)
			require.Equal(t, tc.method, result.Boundaries[0].CallName)
		})
	}
}

// TestJavaStringCatalogReturnChain uses a declared String result for the following receiver.
func TestJavaStringCatalogReturnChain(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableSemanticPhase = false
	cfg.EnableStdlibCallableFallback = false
	graph, _, _ := IndexFixture(t, NewRepoFixture().AddFile("Service.java", "class Service { int inspect(String value) { return value.substring(1).length(); } }"), cfg)
	service, err := queryserv.NewService(graph)
	require.NoError(t, err)
	result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "inspect", Depth: 1})
	require.NoError(t, err)
	require.Empty(t, result.Boundaries)
	actual := make([]string, 0, len(result.Nodes))
	for _, node := range result.Nodes {
		actual = append(actual, node.QualName)
		require.Empty(t, node.FilePath)
		require.Equal(t, basetypes.ModuleStandardLibrary, node.ModuleClass)
	}
	require.ElementsMatch(t, []string{"java.lang.String.substring", "java.lang.String.length"}, actual)
	require.Len(t, result.Edges, 2)
}

// TestJavaDeclaredReceiverQueryKeepsStaticType checks writes, fields and constructor-initialized locals.
func TestJavaDeclaredReceiverQueryKeepsStaticType(t *testing.T) {
	for _, tc := range []struct{ name, source, target string }{
		{"loop", `class Service { int inspect(String input, boolean again) { String value = input; while (again) { value = input; return value.length(); } return 0; } }`, "java.lang.String.length"},
		{"branch", `class Service { int inspect(String input, boolean again) { String value = input; if (again) { value = input; } return value.length(); } }`, "java.lang.String.length"},
		{"field", `class Service { String value; int inspect(String input, boolean again) { value = input; if (again) { value = input; } return value.length(); } }`, "java.lang.String.length"},
		{"builder parameter", `class Service { int inspect(StringBuilder value) { return value.length(); } }`, "java.lang.StringBuilder.length"},
		{"builder local", `class Service { int inspect() { StringBuilder value = new StringBuilder(); return value.length(); } }`, "java.lang.StringBuilder.length"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase = false
			cfg.EnableStdlibCallableFallback = false
			graph, _, _ := IndexFixture(t, NewRepoFixture().AddFile("Service.java", tc.source), cfg)
			service, err := queryserv.NewService(graph)
			require.NoError(t, err)
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "inspect", Depth: 1})
			require.NoError(t, err)
			var actual []string
			for _, node := range result.Nodes {
				if node.Name == "length" {
					actual = append(actual, node.QualName)
				}
			}
			require.Equal(t, []string{tc.target}, actual)
			for _, boundary := range result.Boundaries {
				require.NotEqual(t, "length", boundary.CallName)
			}
		})
	}
}
