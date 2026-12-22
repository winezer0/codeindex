package traverse

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaDispatchSignaturesFollowMethodBindings preserves unknown parameters and conservative invalid signatures.
func TestJavaDispatchSignaturesFollowMethodBindings(t *testing.T) {
	for _, test := range []struct {
		name      string
		language  string
		kind      basetypes.NodeKind
		meta      map[string]any
		duplicate bool
		want      javaMethodDispatchSignature
	}{
		{name: "unknown language", kind: basetypes.KindParam, meta: map[string]any{basetypes.MetaPosition: float64(1), basetypes.MetaType: "String"}, want: javaMethodDispatchSignature{[]string{"String"}, true}},
		{name: "unsupported numeric representation", kind: basetypes.KindParam, meta: map[string]any{basetypes.MetaPosition: json.Number("1"), basetypes.MetaType: "String"}},
		{name: "other language", language: basetypes.LanguageGo, kind: basetypes.KindParam, meta: map[string]any{basetypes.MetaPosition: 1, basetypes.MetaType: "String", basetypes.MetaVariadic: true}, want: javaMethodDispatchSignature{[]string{"String[]"}, true}},
		{name: "unknown type", kind: basetypes.KindParam, meta: map[string]any{basetypes.MetaPosition: 1}},
		{name: "unknown position", kind: basetypes.KindParam, meta: map[string]any{basetypes.MetaType: "String"}},
		{name: "invalid type", kind: basetypes.KindParam, meta: map[string]any{basetypes.MetaPosition: 1, basetypes.MetaType: "List<String"}},
		{name: "duplicate position", kind: basetypes.KindParam, meta: map[string]any{basetypes.MetaPosition: 1, basetypes.MetaType: "String"}, duplicate: true},
		{name: "wrong node kind", kind: basetypes.KindFunction, meta: map[string]any{basetypes.MetaPosition: 1, basetypes.MetaType: "String"}},
		{name: "generic is not a value parameter", kind: basetypes.KindGenericParam},
	} {
		t.Run(test.name, func(t *testing.T) {
			nodes := map[string]*basetypes.Node{
				"java":      {ID: "java", Kind: basetypes.KindMethod, Language: basetypes.LanguageJava, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))},
				"other":     {ID: "other", Kind: basetypes.KindMethod, Language: basetypes.LanguageGo},
				"parameter": {ID: "parameter", Kind: test.kind, Language: test.language, Meta: test.meta},
			}
			edge := &basetypes.Edge{From: "parameter", To: "java", Kind: basetypes.EdgeParamOf}
			edges := []*basetypes.Edge{edge, {From: "parameter", To: "other", Kind: basetypes.EdgeParamOf}, {From: "missing", To: "missing-method", Kind: basetypes.EdgeParamOf}}
			if test.duplicate {
				edges = append(edges, edge)
			}
			require.Equal(t, map[string]javaMethodDispatchSignature{"java": test.want}, javaMethodDispatchSignatures(nodes, edges))
		})
	}
}

func TestMethodDispatchProjectorMatchesJavaParameterSignature(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "consumer-interface", Kind: basetypes.KindInterface, Name: "Consumer", Language: basetypes.LanguageJava})
	addQueryNode(graph, &basetypes.Node{ID: "first-implementation", Kind: basetypes.KindType, Name: "FirstConsumer", Language: basetypes.LanguageJava})
	addQueryNode(graph, &basetypes.Node{ID: "second-implementation", Kind: basetypes.KindType, Name: "SecondConsumer", Language: basetypes.LanguageJava})
	addQueryEdge(graph, "first-implementation", "consumer-interface", basetypes.EdgeImplements)
	addQueryEdge(graph, "second-implementation", "consumer-interface", basetypes.EdgeImplements)

	addJavaDispatchMethodFixture(graph, "interface-consume", "consumer-interface", "Consumer", "String", "Integer")
	addQueryNode(graph, &basetypes.Node{ID: "method-type-parameter", Kind: basetypes.KindGenericParam, Language: basetypes.LanguageJava})
	addQueryEdge(graph, "method-type-parameter", "interface-consume", basetypes.EdgeParamOf)
	addJavaDispatchMethodFixture(graph, "first-consume", "first-implementation", "FirstConsumer", "String", "Integer")
	addJavaDispatchMethodFixture(graph, "first-overload", "first-implementation", "FirstConsumer", "Integer", "String")
	addJavaDispatchMethodFixture(graph, "first-unknown", "first-implementation", "FirstConsumer", "", "")
	addJavaDispatchMethodFixture(graph, "second-consume", "second-implementation", "SecondConsumer", "String", "Integer")

	projector := mustMethodDispatchProjector(t, graph)
	edges, err := projector.OutgoingContext(context.Background(), "interface-consume", Policy{IncludeMethodDispatch: true})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"first-consume", "second-consume"}, methodDispatchTargets(edges))
}

func TestJavaMethodDispatchParameterTypeNormalization(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		variadic bool
		want     string
	}{
		{name: "generic erasure", raw: "java.util.List<String>", want: "java.util.List"},
		{name: "varargs", raw: "String", variadic: true, want: "String[]"},
		{name: "varargs spelling", raw: "String...", variadic: true, want: "String[]"},
		{name: "array", raw: "String[]", want: "String[]"},
		{name: "malformed generic", raw: "List<String", want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, normalizeJavaDispatchParameterType(test.raw, test.variadic))
		})
	}
}

func addJavaDispatchMethodFixture(graph *graph_memory.Graph, methodID, ownerID, ownerName string, parameterTypes ...string) {
	method := &basetypes.Node{
		ID: methodID, Kind: basetypes.KindMethod, Name: "consume", TypeName: ownerName,
		Language: basetypes.LanguageJava, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(len(parameterTypes))),
	}
	addQueryNode(graph, method)
	addQueryEdge(graph, methodID, ownerID, basetypes.EdgeMemberOf)
	for index, parameterType := range parameterTypes {
		parameterID := methodID + "-param-" + strconv.Itoa(index+1)
		meta := map[string]any{basetypes.MetaPosition: index + 1}
		if parameterType != "" {
			meta[basetypes.MetaType] = parameterType
		}
		addQueryNode(graph, &basetypes.Node{
			ID: parameterID, Kind: basetypes.KindParam, Name: "parameter" + strconv.Itoa(index+1),
			Language: basetypes.LanguageJava, Meta: meta,
		})
		addQueryEdge(graph, parameterID, methodID, basetypes.EdgeParamOf)
	}
}

func methodDispatchTargets(edges []*basetypes.Edge) []string {
	targets := make([]string, 0, len(edges))
	for _, edge := range edges {
		if edge != nil {
			targets = append(targets, edge.To)
		}
	}
	return targets
}
