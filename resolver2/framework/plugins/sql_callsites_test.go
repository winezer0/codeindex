package plugins

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

func sqlFnNode(g graph_store.Store, id, name string) {
	g.AddNode(&basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: name, FilePath: "schema.sql", Language: "sql"})
}

func sqlCaller(g graph_store.Store, callerID, fn string) *basetypes.Edge {
	g.AddNode(&basetypes.Node{ID: callerID, Kind: basetypes.KindFunction, Name: lastSeg(callerID), FilePath: "app.ts", Language: "typescript"})
	e := &basetypes.Edge{
		From: callerID, To: sqlCallPrefix + fn, Kind: basetypes.EdgeCalls,
		SourceFile: "app.ts", Line: 2, Meta: map[string]any{basetypes.MetaVia: sqlCallsiteVia, "sql_function": fn},
	}
	g.AddEdge(e)
	return e
}

func TestResolveSQLCallsites_Lands(t *testing.T) {
	g := graph_memory.New()
	e := sqlCaller(g, "app.ts::load", "get_user_stats")
	sqlFnNode(g, "schema.sql::get_user_stats", "get_user_stats")

	n := SQLCallsites.Run(g)
	assert.Equal(t, 1, n)
	assert.Equal(t, "schema.sql::get_user_stats", e.To)
	assert.Equal(t, basetypes.OriginASTInferred, e.Origin)
	assert.Equal(t, synth.SynthSQLCallsite, e.Meta[synth.MetaSynthesizedBy])
	require.Len(t, g.GetInEdges("schema.sql::get_user_stats"), 1)
}

func TestResolveSQLCallsites_AmbiguousStaysPlaceholder(t *testing.T) {
	g := graph_memory.New()
	e := sqlCaller(g, "app.ts::load", "calc")
	sqlFnNode(g, "a.sql::calc", "calc")
	sqlFnNode(g, "b.sql::calc", "calc")
	assert.Equal(t, 0, SQLCallsites.Run(g))
	assert.Equal(t, sqlCallPrefix+"calc", e.To, "ambiguous SQL function stays unresolved")
}

func TestResolveSQLCallsites_NoSQLFunction(t *testing.T) {
	g := graph_memory.New()
	sqlCaller(g, "app.ts::load", "ghost")
	assert.Equal(t, 0, SQLCallsites.Run(g))
}

func TestResolveSQLCallsites_Idempotent(t *testing.T) {
	g := graph_memory.New()
	sqlCaller(g, "app.ts::load", "fn")
	sqlFnNode(g, "schema.sql::fn", "fn")
	first := SQLCallsites.Run(g)
	second := SQLCallsites.Run(g)
	assert.Equal(t, first, second)
	assert.Equal(t, 1, second)
}
