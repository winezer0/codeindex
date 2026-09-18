package synthesis

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	java "github.com/winezer0/parser/languages/java"
	javascript "github.com/winezer0/parser/languages/javascript"
)

func TestLanguageRouteBinding_JavaSpringSurvivesFallback(t *testing.T) {
	source := []byte(`import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@RestController
public class ApiController {
    @GetMapping("/run")
    public String handler(String value) { return sink(value); }
    private String sink(String value) { return leaf(value); }
    private String leaf(String value) { return value; }
}`)
	result, err := java.NewJavaExtractor().Extract("ApiController.java", source, nil)
	require.NoError(t, err)
	contracts := ExtractFile(context.Background(), Input{
		FilePath: "ApiController.java", Source: source, Language: basetypes.LanguageJava,
		Nodes: result.Nodes, Edges: result.Edges,
	}, nil)

	route := findHTTPProvider(t, contracts, "http::GET::/run")
	handler := findCallable(t, result.Nodes, "handler")
	require.Equal(t, handler.ID, route.SymbolID)

	graph := &basetypes.ExtractionResult{Nodes: result.Nodes, Edges: result.Edges}
	Append(graph, contracts)
	require.True(t, hasContractProvides(graph.Edges, handler.ID, route))
}

func TestLanguageRouteBinding_ExpressSeparatesMiddleware(t *testing.T) {
	source := []byte(`const express = require('express');
const app = express();
function middleware(req, res, next) { return next(); }
function handler(req, res) { return res.send('ok'); }
app.get('/run', middleware, handler);
`)
	result, err := javascript.NewJavaScriptExtractor().Extract("app.js", source, nil)
	require.NoError(t, err)
	var routeEvents []string
	for _, node := range result.Nodes {
		if node != nil && node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute && node.Meta[basetypes.MetaPath] == "/run" {
			routeEvents = append(routeEvents, node.Meta[basetypes.MetaFramework].(string))
		}
	}
	require.Equal(t, []string{basetypes.FrameworkExpress}, routeEvents)
	contracts := ExtractFile(context.Background(), Input{
		FilePath: "app.js", Source: source, Language: basetypes.LanguageJavaScript,
		Nodes: result.Nodes, Edges: result.Edges,
	}, nil)

	route := findHTTPProvider(t, contracts, "http::GET::/run")
	handler := findCallable(t, result.Nodes, "handler")
	require.Equal(t, handler.ID, route.SymbolID)
	require.Equal(t, []string{"middleware", "handler"}, route.Meta[basetypes.MetaRouteHandlers])

	graph := &basetypes.ExtractionResult{Nodes: result.Nodes, Edges: result.Edges}
	Append(graph, contracts)
	require.True(t, hasContractProvides(graph.Edges, handler.ID, route))
}

func TestMergeContracts_PrefersParserOriginOnEqualRouteState(t *testing.T) {
	contracts := mergeContracts([]contractmodel.Contract{
		{ID: "http::GET::/run", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "event-id", FilePath: "ApiController.java", Line: 5, Origin: basetypes.OriginTextMatched},
		{ID: "http::GET::/run", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			SymbolID: "method-id", FilePath: "ApiController.java", Line: 5, Origin: basetypes.OriginASTResolved},
	})
	require.Len(t, contracts, 1)
	require.Equal(t, "method-id", contracts[0].SymbolID)
}

func findHTTPProvider(t *testing.T, contracts []contractmodel.Contract, id string) contractmodel.Contract {
	t.Helper()
	for _, contract := range contracts {
		if contract.ID == id && contract.Role == contractmodel.RoleProvider {
			return contract
		}
	}
	t.Fatalf("missing HTTP provider %s in %#v", id, contracts)
	return contractmodel.Contract{}
}

func findCallable(t *testing.T, nodes []*basetypes.Node, name string) *basetypes.Node {
	t.Helper()
	for _, node := range nodes {
		if node != nil && node.Name == name && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod) {
			return node
		}
	}
	t.Fatalf("missing callable %s", name)
	return nil
}

func hasContractProvides(edges []*basetypes.Edge, from string, contract contractmodel.Contract) bool {
	contractID := contractmodel.ContractNodeID(contract)
	for _, edge := range edges {
		if edge != nil && edge.From == from && edge.To == contractID && edge.Kind == basetypes.EdgeProvides {
			return true
		}
	}
	return false
}
