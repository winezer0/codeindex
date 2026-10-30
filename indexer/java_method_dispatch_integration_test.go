package indexer_test

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaMethodDispatchProjectionUsesIndexedSignatures verifies Java parser facts survive indexing and filter overloads.
func TestJavaMethodDispatchProjectionUsesIndexedSignatures(t *testing.T) {
	graph, _, result := IndexVulnDemoFixture(t, filepath.Join("ast-binding", "java-dispatch"), DefaultConfig())
	require.Equal(t, 4, result.FileCount)

	nodes := testutil.AllNodes(t, t.Context(), graph)
	edges := testutil.AllEdges(t, t.Context(), graph)
	nodesByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		nodesByID[node.ID] = node
	}

	methodsByOwner := make(map[string][]*basetypes.Node)
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		method, owner := nodesByID[edge.From], nodesByID[edge.To]
		if method != nil && owner != nil && method.Kind == basetypes.KindMethod && method.Name == "consume" {
			methodsByOwner[owner.Name] = append(methodsByOwner[owner.Name], method)
		}
	}
	require.Len(t, methodsByOwner["JavaDispatch"], 1)
	require.Len(t, methodsByOwner["JavaFirst"], 2)
	require.Len(t, methodsByOwner["JavaSecond"], 1)

	parameterTypes := func(method *basetypes.Node) []string {
		type positionedType struct {
			position int
			typeName string
		}
		var parameters []positionedType
		for _, edge := range edges {
			if edge.Kind != basetypes.EdgeParamOf || edge.To != method.ID {
				continue
			}
			parameter := nodesByID[edge.From]
			if parameter == nil || parameter.Kind != basetypes.KindParam {
				continue
			}
			position, positionOK := parameter.Meta[basetypes.MetaPosition].(int)
			typeName, typeOK := parameter.Meta[basetypes.MetaType].(string)
			require.True(t, positionOK && position > 0, "Java formal parameter has no valid position: %#v", parameter.Meta)
			require.True(t, typeOK && typeName != "", "Java formal parameter has no type: %#v", parameter.Meta)
			parameters = append(parameters, positionedType{position: position, typeName: typeName})
		}
		sort.Slice(parameters, func(left, right int) bool {
			return parameters[left].position < parameters[right].position
		})
		types := make([]string, len(parameters))
		for index, parameter := range parameters {
			types[index] = parameter.typeName
		}
		return types
	}

	interfaceMethod := methodsByOwner["JavaDispatch"][0]
	interfaceSignature := parameterTypes(interfaceMethod)
	require.Len(t, interfaceSignature, 1)

	var firstMatchingMethod, firstOverload *basetypes.Node
	for _, method := range methodsByOwner["JavaFirst"] {
		signature := parameterTypes(method)
		if strings.Join(signature, "\x00") == strings.Join(interfaceSignature, "\x00") {
			firstMatchingMethod = method
		} else {
			firstOverload = method
			require.Len(t, signature, 1)
		}
	}
	require.NotNil(t, firstMatchingMethod)
	require.NotNil(t, firstOverload)
	require.Equal(t, interfaceSignature, parameterTypes(methodsByOwner["JavaSecond"][0]))

	interfaceOwnerID := interfaceMethodOwnerID(edges, interfaceMethod.ID)
	require.NotEmpty(t, interfaceOwnerID)
	implementedOwners := make(map[string]bool)
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeImplements && edge.To == interfaceOwnerID {
			owner := nodesByID[edge.From]
			if owner != nil {
				implementedOwners[owner.Name] = true
			}
		}
	}
	require.True(t, implementedOwners["JavaFirst"], "JavaFirst implementation relation is missing")
	require.True(t, implementedOwners["JavaSecond"], "JavaSecond implementation relation is missing")

	projector, err := traverse.NewMethodDispatchProjector(t.Context(), graph)
	require.NoError(t, err)
	projected, err := projector.OutgoingContext(t.Context(), interfaceMethod.ID, traverse.Policy{IncludeMethodDispatch: true})
	require.NoError(t, err)
	projectedIDs := make([]string, 0, len(projected))
	for _, edge := range projected {
		projectedIDs = append(projectedIDs, edge.To)
	}
	require.ElementsMatch(t, []string{firstMatchingMethod.ID, methodsByOwner["JavaSecond"][0].ID}, projectedIDs)
	require.NotContains(t, projectedIDs, firstOverload.ID)

	var callerMethod *basetypes.Node
	for _, node := range nodes {
		if node.Name == "invoke" && node.Kind == basetypes.KindMethod {
			callerMethod = node
		}
	}
	require.NotNil(t, callerMethod)
	var callerTargetsInterface bool
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeCalls && edge.From == callerMethod.ID && edge.To == interfaceMethod.ID {
			callerTargetsInterface = true
		}
	}
	require.True(t, callerTargetsInterface, "indexed call does not retain the interface method target")
}

// interfaceMethodOwnerID returns the owner reached by the indexed method's member_of edge.
func interfaceMethodOwnerID(edges []*basetypes.Edge, methodID string) string {
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeMemberOf && edge.From == methodID {
			return edge.To
		}
	}
	return ""
}
