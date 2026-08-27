package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/golang"
)

func TestGoParserSQLiteResolverPromotesEmbeddedMethod(t *testing.T) {
	ctx := context.Background()
	source := []byte(`package demo

type Embedded struct{}

func (Embedded) Run() {}

type Wrapper struct {
	Embedded
}

func Use(w Wrapper) {
	w.Run()
}
`)
	result, err := golang.NewGoExtractor().Extract("demo.go", source, nil)
	require.NoError(t, err)
	result.NormalizeEdges()
	result.DeduplicateEdges()

	var composeCount int
	for _, edge := range result.Edges {
		if edge != nil && edge.Kind == basetypes.EdgeComposes && edge.Meta[basetypes.MetaPromotesMethods] == true {
			composeCount++
		}
	}
	require.Positive(t, composeCount)

	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	require.NoError(t, store.AddBatchContext(ctx, result.Nodes, result.Edges))

	_, err = New(store).ResolveAllResult(ctx)
	require.NoError(t, err)

	var promotedTarget string
	for _, node := range result.Nodes {
		if node != nil && node.Kind == basetypes.KindMethod && node.Name == "Run" && node.TypeName == "Embedded" {
			promotedTarget = node.ID
			break
		}
	}
	require.NotEmpty(t, promotedTarget)
	edges, err := store.GetOutEdgesContext(ctx, findFunctionID(result.Nodes, "Use"))
	require.NoError(t, err)
	var resolved bool
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To == promotedTarget {
			resolved = true
			break
		}
	}
	require.True(t, resolved, "parser -> SQLite -> resolver should resolve the promoted method")
}

func TestGoParserSQLiteResolverPromotesCrossPackageEmbeddedMethod(t *testing.T) {
	ctx := context.Background()
	clientSource := []byte(`package client

type Client struct{}

func (Client) Ping() {}
`)
	appSource := []byte(`package app

import "pkg/client"

type Wrapper struct {
	client.Client
}

func Use(w Wrapper) {
	w.Ping()
}
`)
	clientResult, err := golang.NewGoExtractor().Extract("pkg/client/client.go", clientSource, nil)
	require.NoError(t, err)
	appResult, err := golang.NewGoExtractor().Extract("src/main.go", appSource, nil)
	require.NoError(t, err)
	clientResult.NormalizeEdges()
	clientResult.DeduplicateEdges()
	appResult.NormalizeEdges()
	appResult.DeduplicateEdges()

	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	require.NoError(t, store.AddBatchContext(ctx, clientResult.Nodes, clientResult.Edges))
	require.NoError(t, store.AddBatchContext(ctx, appResult.Nodes, appResult.Edges))
	resolverContext, err := buildResolverContext(ctx, store)
	require.NoError(t, err)
	wrapperID := findTypeID(appResult.Nodes, "Wrapper")
	clientID := findTypeID(clientResult.Nodes, "Client")
	require.NotEmpty(t, wrapperID)
	require.NotEmpty(t, clientID)
	require.Contains(t, resolverContext.methodSetParents[wrapperID], methodSetRelation{targetID: clientID})

	_, err = New(store).ResolveAllResult(ctx)
	require.NoError(t, err)

	var promotedTarget string
	for _, node := range clientResult.Nodes {
		if node != nil && node.Kind == basetypes.KindMethod && node.Name == "Ping" && node.TypeName == "Client" {
			promotedTarget = node.ID
			break
		}
	}
	require.NotEmpty(t, promotedTarget)
	edges, err := store.GetOutEdgesContext(ctx, findFunctionID(appResult.Nodes, "Use"))
	require.NoError(t, err)
	var resolved bool
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To == promotedTarget {
			resolved = true
			break
		}
	}
	if !resolved {
		for _, edge := range edges {
			t.Logf("edge: %+v", edge)
		}
	}
	require.True(t, resolved, "cross-package parser -> SQLite -> resolver should resolve the promoted method")
}

func findFunctionID(nodes []*basetypes.Node, name string) string {
	for _, node := range nodes {
		if node != nil && node.Kind == basetypes.KindFunction && node.Name == name {
			return node.ID
		}
	}
	return ""
}

func findTypeID(nodes []*basetypes.Node, name string) string {
	for _, node := range nodes {
		if node != nil && (node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface) && node.Name == name {
			return node.ID
		}
	}
	return ""
}
