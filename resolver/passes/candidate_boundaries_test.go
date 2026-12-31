package passes

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
)

// TestDynamicCandidateBoundaries retains only candidates consistent with import, scope and invocation facts.
func TestDynamicCandidateBoundaries(t *testing.T) {
	for _, name := range []string{"exact", "language", "package", "scope", "arity", "direct import", "wrong import", "relative import", "imported type", "wrong imported type", "default import"} {
		t.Run(name, func(t *testing.T) {
			caller := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction, FilePath: "src/main.go", ScopeID: "scope", Language: basetypes.LanguageGo}
			candidate := &basetypes.Node{Name: "Run", Kind: basetypes.KindMethod, FilePath: "src/pkg/worker.go", PkgName: "pkg", TypeName: "Worker", ScopeID: "scope", Language: basetypes.LanguageGo, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}
			candidate.InitNodeID()
			edge := &basetypes.Edge{To: (basetypes.ToNode{Name: "Run", NodeKind: basetypes.KindMethod, PkgName: "pkg", Language: basetypes.LanguageGo}).InitToNodeID(), ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}
			constraint := dynamicImportConstraint{}
			want := true
			switch name {
			case "language":
				candidate.Language = basetypes.LanguagePython
				want = false
			case "package":
				candidate.PkgName = "other"
				want = false
			case "scope":
				candidate.ScopeID = "other"
				want = false
			case "arity":
				candidate.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(2))
				want = false
			case "direct import":
				constraint = dynamicImportConstraint{direct: true, importPath: "pkg"}
			case "wrong import":
				constraint = dynamicImportConstraint{direct: true, importPath: "missing"}
				want = false
			case "relative import":
				constraint = dynamicImportConstraint{direct: true, importPath: "./pkg/worker"}
			case "imported type":
				constraint = dynamicImportConstraint{direct: true, importPath: "pkg", importedName: "Worker"}
				candidate.TypeName = "example.Worker"
			case "wrong imported type":
				constraint = dynamicImportConstraint{direct: true, importPath: "pkg", importedName: "Other"}
				want = false
			case "default import":
				constraint = dynamicImportConstraint{direct: true, importPath: "pkg", importedName: "default"}
			}
			result := filterDynamicCandidates(edge, caller, []*basetypes.Node{nil, {Kind: basetypes.KindType}, candidate}, nil, constraint)
			if want {
				require.Equal(t, []*basetypes.Node{candidate}, result)
			} else {
				require.Empty(t, result)
			}
		})
	}
}

// TestBuiltinFilteringUsesResolvedIdentity exercises both builtin passes with explicit configured filtering.
func TestBuiltinFilteringUsesResolvedIdentity(t *testing.T) {
	for _, language := range []string{basetypes.LanguageGo, basetypes.LanguagePython} {
		t.Run(language, func(t *testing.T) {
			graph := graph_memory.New()
			owner := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction, Language: language, FilePath: "service"}
			owner.InitNodeID()
			require.NoError(t, graph.AddNodeContext(t.Context(), owner))
			call := &basetypes.Edge{From: owner.ID, To: (basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction, Language: language}).InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: owner.FilePath, Line: 1, SourceCol: 1, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}
			require.NoError(t, graph.AddEdgeContext(t.Context(), call))
			filter := callfilter.NewFilter(map[string]map[basetypes.SystemLayer]map[string]map[string]callfilter.Match{language: {basetypes.SystemLayerBuiltin: {"": {"len": {RuleID: "unit.length", Reason: "explicit unit policy"}}}}})
			var stats callfilter.Stats
			var count int
			var err error
			if language == basetypes.LanguageGo {
				count, stats, err = ResolveBuiltinsWithFilter(t.Context(), graph, filter)
			} else {
				count, stats, err = ResolveLanguageBuiltinsWithFilter(t.Context(), graph, filter)
			}
			require.NoError(t, err)
			require.Zero(t, count)
			require.Equal(t, map[string]int{"unit.length": 1}, stats.FilteredCallsByRule)
			edges, err := graph.GetOutEdgesContext(t.Context(), owner.ID)
			require.NoError(t, err)
			require.Empty(t, edges)
		})
	}
}

// TestGoBuiltinReferenceMaterialization keeps non-call builtin references canonical without call filtering.
func TestGoBuiltinReferenceMaterialization(t *testing.T) {
	graph := graph_memory.New()
	owner := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, FilePath: "service.go"}
	owner.InitNodeID()
	unknown := (basetypes.ToNode{Name: "len", Language: basetypes.LanguageGo}).InitToNodeID()
	require.NoError(t, graph.AddNodeContext(t.Context(), owner))
	require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: owner.ID, To: unknown, Kind: basetypes.EdgeReferences}))
	count, _, err := ResolveBuiltinsWithFilter(t.Context(), graph, nil)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	edges, err := graph.GetOutEdgesContext(t.Context(), owner.ID)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	node, err := graph_store.ReadNodeStrict(t.Context(), graph, edges[0].To)
	require.NoError(t, err)
	require.NotNil(t, node)
	require.True(t, node.HasNativeIdentity())
	target := node.IdentityTarget()
	require.True(t, target.IsResolved)
	require.Equal(t, "len", target.Name)
	require.Equal(t, basetypes.KindFunction, target.NodeKind)
	require.Equal(t, basetypes.SystemLayerBuiltin, target.SystemLayer)
	require.Equal(t, basetypes.EdgeReferences, edges[0].Kind)
}
