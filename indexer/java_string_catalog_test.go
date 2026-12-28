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
