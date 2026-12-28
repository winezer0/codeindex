package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/resolver/javacontext"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaContextCatalogBoundary checks restored facts and SDK-free catalog identity.
func TestJavaContextCatalogBoundary(t *testing.T) {
	anchor := builtinBoundaryNode(t, "inspect", "Use.java", basetypes.LanguageJava, basetypes.KindMethod)
	store := newTestStore()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{anchor}, nil))
	source := &javaContextSource{ctx: mustBuildResolverContext(t, t.Context(), store), anchor: anchor, active: map[basetypes.LexicalPosition]bool{}}
	for _, tc := range []struct {
		raw, want string
		ok        bool
	}{
		{"String", "java.lang.String", true}, {"int", "int", true},
		{"Missing", "", false}, {"java.util.List<String>", "java.util.List<java.lang.String>", true},
		{"String<", "", false},
	} {
		got, ok := source.Declared(tc.raw, nil)
		require.Equal(t, tc.ok, ok, tc.raw)
		if ok {
			require.Equal(t, tc.want, got.String())
		}
	}
	got, ok := source.Declared("T", []string{"T"})
	require.True(t, ok)
	require.Equal(t, "?", got.String())
	sig, ok := source.Method(javacontext.Type{Name: "java.util.Collection"}, "stream", 0)
	require.True(t, ok)
	require.Equal(t, "java.util.stream.Stream<E>", sig.Result.String())
	_, ok = source.Method(javacontext.Type{Name: "java.util.Collection"}, "stream", 1)
	require.False(t, ok)
	_, ok = source.Method(javacontext.Type{Name: "missing.Type"}, "stream", 0)
	require.False(t, ok)
	sig, ok = source.Functional(javacontext.Type{Name: "java.util.function.Function"})
	require.True(t, ok)
	require.Len(t, sig.Parameters, 1)
	_, ok = source.Functional(javacontext.Type{Name: "java.lang.String"})
	require.False(t, ok)
	_, ok = source.Binding(basetypes.LexicalPosition{Line: 1})
	require.False(t, ok)
}

// TestJavaContextRejectsMalformedSignature prevents bad persistence facts becoming zero-arity methods.
func TestJavaContextRejectsMalformedSignature(t *testing.T) {
	owner := builtinBoundaryNode(t, "Convert", "Convert.java", basetypes.LanguageJava, basetypes.KindInterface)
	method := builtinBoundaryNode(t, "apply", "Convert.java", basetypes.LanguageJava, basetypes.KindMethod)
	owner.Meta = map[string]any{basetypes.MetaTypeParams: []any{"T"}}
	arity := basetypes.ExactArity(1)
	method.ArgCount = &arity
	method.InitNodeID()
	store := newTestStore()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{owner, method}, nil))
	source := &javaContextSource{ctx: mustBuildResolverContext(t, t.Context(), store), anchor: owner}
	for _, raw := range []any{nil, "String", []any{42}, []string{}, []string{"Missing"}} {
		method.Meta = map[string]any{basetypes.MetaParamTypes: raw, basetypes.MetaReturnType: "int"}
		_, ok := source.sourceSignature(owner, method)
		require.False(t, ok, "%#v", raw)
	}
	method.Meta = map[string]any{basetypes.MetaParamTypes: []any{"T"}, basetypes.MetaReturnType: "int"}
	sig, ok := source.sourceSignature(owner, method)
	require.True(t, ok)
	require.Equal(t, "T", sig.Parameters[0].Name)
	require.Nil(t, javaContextStrings([]any{"T", 4}))
	require.True(t, javaContextEmptyStrings([]string(nil)))
	require.True(t, javaContextEmptyStrings([]any(nil)))
	require.False(t, javaContextEmptyStrings(42))
}
