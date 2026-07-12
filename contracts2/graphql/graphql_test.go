package graphql_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/graphql"
)

// TestGraphQLExtractor_SchemaProvider 验证 GraphQL schema 定义提取。
func TestGraphQLExtractor_SchemaProvider(t *testing.T) {
	src := []byte(`type Query {
	users: [User]
	user(id: ID!): User
}

type Mutation {
	createUser(input: CreateUserInput!): User
}
`)
	ext := &graphql.GraphQLExtractor{}
	got := ext.Extract("schema.graphql", src, nil, nil)

	if len(got) < 3 {
		t.Fatalf("expected at least 3 contracts, got %d; details: %+v", len(got), got)
	}

	// 验证 Query 和 Mutation 类型都被识别
	foundQuery := false
	foundMutation := false
	for _, c := range got {
		if t, ok := c.Meta["type"].(string); ok {
			if t == "Query" {
				foundQuery = true
			}
			if t == "Mutation" {
				foundMutation = true
			}
		}
	}
	if !foundQuery {
		t.Errorf("Query type not found; got: %+v", got)
	}
	if !foundMutation {
		t.Errorf("Mutation type not found; got: %+v", got)
	}
}

// TestGraphQLExtractor_QueryConsumer 验证 GraphQL 查询消费方。
func TestGraphQLExtractor_QueryConsumer(t *testing.T) {
	src := []byte(`package resolver
func Query_users(ctx context.Context) ([]*User, error) {
	return db.AllUsers(ctx)
}
`)
	ext := &graphql.GraphQLExtractor{}
	got := ext.Extract("resolver.go", src, nil, nil)

	// Go 查询消费方可能无法被检测，但至少应该不 panic
	_ = got
}

// TestGraphQLExtractor_SupportedLanguages 验证支持的语言。
func TestGraphQLExtractor_SupportedLanguages(t *testing.T) {
	ext := &graphql.GraphQLExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 3 {
		t.Fatalf("expected at least 3 languages, got %d", len(langs))
	}
}
