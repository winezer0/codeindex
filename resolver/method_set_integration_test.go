package resolver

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

	_, err = New(store).ResolveAll(ctx)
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

func findFunctionID(nodes []*basetypes.Node, name string) string {
	for _, node := range nodes {
		if node != nil && node.Kind == basetypes.KindFunction && node.Name == name {
			return node.ID
		}
	}
	return ""
}
