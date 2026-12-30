package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestFactoryBindingsUseActualInvocationShape excludes a shared declaration envelope from per-call facts.
func TestFactoryBindingsUseActualInvocationShape(t *testing.T) {
	maximum := 3
	callee := &basetypes.Node{Name: "New", PkgName: "example/client", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, ArgCount: &basetypes.ArityRange{Min: 1, Max: &maximum}}
	callee.InitNodeID()
	binding := &basetypes.Edge{From: callee.ID, To: "value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 2, SourceCol: 10}
	call := &basetypes.Edge{From: "caller", To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 2, SourceCol: 10,
		ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1)), Meta: map[string]any{basetypes.MetaArgTypes: []string{"[]string"}, basetypes.MetaCallVariadicExpanded: true}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{callee.ID: callee}, callsBySite: buildCallsiteIndex([]*basetypes.Edge{call})}
	facts := factoryBindingFacts(New(graph_memory.New()), ctx, map[*basetypes.Edge]struct{}{binding: {}})
	require.Len(t, facts, 1)
	require.Equal(t, basetypes.ArityPtr(basetypes.ExactArity(1)), facts[0].Callee.ArgCount)
	require.Equal(t, []string{"[]string"}, facts[0].Callee.ArgumentTypes)
	require.True(t, facts[0].Callee.Expanded)
	ctx.callsBySite = nil
	facts = factoryBindingFacts(New(graph_memory.New()), ctx, map[*basetypes.Edge]struct{}{binding: {}})
	require.Nil(t, facts[0].Callee.ArgCount, "missing actual invocation facts must remain unknown")
	require.False(t, facts[0].Callee.Expanded)
}
