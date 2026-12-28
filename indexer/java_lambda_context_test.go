package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaLambdaContextPublicQueries verifies SDK-free contextual receiver projection through public queries.
func TestJavaLambdaContextPublicQueries(t *testing.T) {
	for _, tc := range []struct {
		name, contract, source string
		want                   []string
	}{
		{"direct interface", `package sample; public interface Convert<T> { T apply(String value); }`, `package sample; class Use { void inspect() { Convert<String> fn = value -> value.substring(1); } }`, []string{"java.lang.String.substring"}},
		{"generic substitution", `package sample; public interface Convert<T> { int apply(T value); }`, `package sample; class Use { void inspect() { Convert<String> fn = value -> value.length(); } }`, []string{"java.lang.String.length"}},
		{"map argument", `package sample; public interface Convert<T,E extends Throwable> { T apply(String value) throws E; }`, `package sample; import java.util.Map; class Use { void inspect(Map<Class<?>,Convert<?,? extends Throwable>> map) { map.put(Character.class, value -> value.charAt(0)); } }`, []string{"java.lang.String.charAt"}},
		{"stream chain", `package sample; import java.util.Collection; class Options { Collection<Option> getOptions() { return null; } } class Option { String getSince() { return null; } }`, `package sample; class Use { void inspect(Options options) { options.getOptions().stream().map(value -> value.getSince().length()); } }`, []string{"sample.Option.getSince", "java.lang.String.length"}},
		{"nested context", `package sample; public interface Convert<T> { int apply(T value); }`, `package sample; class Use { void inspect() { Convert<String> outer = value -> { Convert<StringBuilder> inner = item -> item.length(); return value.length(); }; } }`, []string{"java.lang.String.length", "java.lang.StringBuilder.length"}},
		{"nonfunctional interface", `package sample; public interface Convert<T> { int first(T value); int second(T value); }`, `package sample; class Use { void inspect() { Convert<String> fn = value -> value.length(); } }`, nil},
		{"type variable shadows class", `package sample; class T { int length() { return 0; } } public interface Convert<U> { int apply(U value); }`, `package sample; class Use { <T> void inspect() { Convert<T> fn = value -> value.length(); } }`, nil},
		{"ambiguous overload", `package sample; public interface Convert<T> { int apply(T value); } class Factory { void take(Convert<String> fn) {} void take(java.util.function.Function<String,Integer> fn) {} }`, `package sample; class Use { void inspect(Factory factory) { factory.take(value -> value.length()); } }`, nil},
		{"inaccessible contextual method", `package sample; public interface Convert<T> { int apply(T value); } class Factory { private void take(Convert<String> fn) {} }`, `package sample; class Use { void inspect(Factory factory) { factory.take(value -> value.length()); } }`, nil},
		{"raw generic", `package sample; public interface Convert<T> { int apply(T value); }`, `package sample; class Use { void inspect() { Convert fn = value -> value.length(); } }`, nil},
		{"unknown generic", `package sample; public interface Convert<T> { int apply(T value); }`, `package sample; class Use { void inspect() { Convert<?> fn = value -> value.length(); } }`, nil},
		{"inherited interface", `package sample; interface Parent<T> { int apply(T value); } interface Convert<T> extends Parent<T> { }`, `package sample; class Use { void inspect() { Convert<String> fn = value -> value.length(); } }`, nil},
		{"default member", `package sample; public interface Convert<T> { int apply(T value); default int other() { return 0; } static int helper() { return 0; } }`, `package sample; class Use { void inspect() { Convert<String> fn = value -> value.length(); } }`, []string{"java.lang.String.length"}},
		{"vendor identity", `package vendor; public interface Convert<T> { int apply(T value); }`, `package sample; import vendor.Convert; class Use { void inspect() { Convert<StringBuilder> fn = value -> value.length(); } }`, []string{"java.lang.StringBuilder.length"}},
		{"missing vendor interface", `package sample; public interface Convert<T> { int apply(T value); }`, `package sample; import missing.Convert; class Use { void inspect() { Convert<String> fn = value -> value.length(); } }`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase = false
			cfg.EnableStdlibCallableFallback = false
			graph, _, _ := IndexFixture(t, NewRepoFixture().AddFile("Convert.java", tc.contract).AddFile("Use.java", tc.source), cfg)
			service, err := queryserv.NewService(graph)
			require.NoError(t, err)
			closures, err := graph_store.ReadNodesByKindStrict(t.Context(), graph, basetypes.KindClosure)
			require.NoError(t, err)
			var got []string
			for closure := range closures {
				result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: closure.ID, Depth: 1})
				require.NoError(t, err)
				for _, node := range result.Nodes {
					got = append(got, node.QualName)
				}
				if len(tc.want) > 0 {
					require.Empty(t, result.Boundaries)
				} else {
					require.NotEmpty(t, result.Boundaries)
				}
			}
			require.ElementsMatch(t, tc.want, got)
		})
	}
}
