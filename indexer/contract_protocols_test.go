package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexCtx_GraphQLContractTruth verifies that GraphQL fields are precisely matched through the complete indexing pipeline.
func TestIndexCtx_GraphQLContractTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract integration fixture in short mode")
	}
	fixture := NewRepoFixture().AddFile("schema.graphql", `type Query {
  user(id: ID!): User
  users: [User]
}
`).AddFile("client.go", `package api
const query = `+"`"+`query GetUser($id: ID!) {
  user(id: $id) { name }
}`+"`"+`
func fetchUser() {}
`)

	graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
	provider := requireContractNode(t, graph_testutil.AllNodes(t, context.Background(), graph), "graphql", "provider", "user")
	consumer := requireContractNode(t, graph_testutil.AllNodes(t, context.Background(), graph), "graphql", "consumer", "user")
	requireExactContractMatch(t, graph_testutil.OutEdges(t, context.Background(), graph, consumer.ID), provider.ID)
	decoy := requireContractNode(t, graph_testutil.AllNodes(t, context.Background(), graph), "graphql", "provider", "users")
	require.Nil(t, FindExactEdge(graph, consumer.ID, decoy.ID, basetypes.EdgeMatches))
}

// TestIndexCtx_GRPCContractTruth verifies that proto providers and Go consumers are precisely matched through the complete indexing pipeline.
func TestIndexCtx_GRPCContractTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract integration fixture in short mode")
	}
	fixture := NewRepoFixture().AddFile("user.proto", `syntax = "proto3";
package users;
service UserService {
  rpc GetUser(GetUserRequest) returns (User);
  rpc ListUsers(ListUsersRequest) returns (UserList);
}`).AddFile("client.go", `package client
func fetch(ctx Context, conn Conn) {
  userClient := pb.NewUserServiceClient(conn)
  userClient.GetUser(ctx, request)
}
`)

	graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
	provider := requireContractNode(t, graph_testutil.AllNodes(t, context.Background(), graph), "grpc", "provider", "GetUser")
	consumer := requireContractNode(t, graph_testutil.AllNodes(t, context.Background(), graph), "grpc", "consumer", "GetUser")
	requireExactContractMatch(t, graph_testutil.OutEdges(t, context.Background(), graph, consumer.ID), provider.ID)
	decoy := requireContractNode(t, graph_testutil.AllNodes(t, context.Background(), graph), "grpc", "provider", "ListUsers")
	require.Nil(t, FindExactEdge(graph, consumer.ID, decoy.ID, basetypes.EdgeMatches))
}

// requireExactContractMatch verifies that the consumer has exactly one contract match target.
func requireExactContractMatch(t *testing.T, edges []*basetypes.Edge, providerID string) {
	t.Helper()
	var matches []*basetypes.Edge
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeMatches {
			matches = append(matches, edge)
		}
	}
	require.Len(t, matches, 1)
	require.Equal(t, providerID, matches[0].To)
}

// requireContractNode locates a unique contract node by protocol, role, and field or method.
func requireContractNode(t *testing.T, nodes []*basetypes.Node, protocol, role, operation string) *basetypes.Node {
	t.Helper()
	var matches []*basetypes.Node
	var summaries []map[string]any
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindContract || node.Meta == nil {
			continue
		}
		meta, _ := node.Meta[basetypes.MetaContractMeta].(map[string]any)
		summaries = append(summaries, map[string]any{
			"type": node.Meta[basetypes.MetaType], "role": node.Meta[basetypes.MetaRole], "meta": meta,
		})
		if node.Meta[basetypes.MetaType] != protocol || node.Meta[basetypes.MetaRole] != role {
			continue
		}
		if meta[basetypes.MetaField] == operation || meta[basetypes.MetaMethod] == operation {
			matches = append(matches, node)
		}
	}
	require.Len(t, matches, 1, "contract %s/%s/%s must be unique; contracts=%v", protocol, role, operation, summaries)
	return matches[0]
}
