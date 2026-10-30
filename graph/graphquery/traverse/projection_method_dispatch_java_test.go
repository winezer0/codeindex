package traverse

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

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
