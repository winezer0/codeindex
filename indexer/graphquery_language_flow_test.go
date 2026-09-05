package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestIndexedLanguageCallFlowMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexed multi-language flow fixture in short mode")
	}
	tests := []struct {
		name         string
		file         string
		code         string
		extra        map[string]string
		base         string
		impl         string
		multiHandler bool
	}{
		{
			name: "java spring",
			file: "ApiController.java",
			code: `import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@RestController
public class ApiController {
    @GetMapping("/run")
    public String handler(String value) { middleware(value); return sink(value); }
    private String middleware(String value) { return value; }
    private String sink(String value) { return leaf(value); }
    private String leaf(String value) { return value; }
}`,
			extra: map[string]string{
				"Worker.java":     `public interface Worker { String process(String value); }`,
				"WorkerImpl.java": `public class WorkerImpl implements Worker { public String process(String value) { return value; } }`,
			},
			base: "Worker", impl: "WorkerImpl",
		},
		{
			name: "python flask",
			file: "app.py",
			code: `from flask import Flask
app = Flask(__name__)
def leaf(value):
    return value
def sink(value):
    return leaf(value)
def middleware(value):
    return value
@app.route('/run')
def handler():
    middleware('value')
    return sink('value')
class Worker:
    def process(self, value):
        return value
class WorkerImpl(Worker):
    def process(self, value):
        return value
`,
			base: "Worker", impl: "WorkerImpl",
		},
		{
			name: "javascript express",
			file: "app.js",
			code: `const express = require('express');
const app = express();
function leaf(value) { return value; }
function sink(value) { return leaf(value); }
function middleware(req, res, next) { return next(); }
function handler(req, res) { middleware(req, res, () => {}); return res.send(sink('value')); }
app.get('/run', middleware, handler);
`,
			extra: map[string]string{
				"worker.js":      `class Worker { process(value) { return value; } }`,
				"worker_impl.js": `class WorkerImpl extends Worker { process(value) { return value; } }`,
			},
			base: "Worker", impl: "WorkerImpl", multiHandler: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := NewRepoFixture().AddFile(test.file, test.code)
			for path, content := range test.extra {
				fixture.AddFile(path, content)
			}
			graph, index, result := IndexFixture(t, fixture, DefaultConfig())
			defer index.Close()
			require.Greater(t, result.NodeCount, 0)
			nodes := graph_testutil.AllNodes(t, t.Context(), graph)
			edges := graph_testutil.AllEdges(t, t.Context(), graph)
			handler := flowNodeByName(t, nodes, "handler")
			middleware := flowNodeByName(t, nodes, "middleware")
			sink := flowNodeByName(t, nodes, "sink")
			leaf := flowNodeByName(t, nodes, "leaf")
			route := providedRouteForHandler(t, nodes, edges, handler.ID)
			require.NotEmpty(t, route.FilePath)
			require.Greater(t, route.StartLine, 0)
			require.Greater(t, handler.StartLine, 0)
			require.Greater(t, sink.StartLine, 0)
			require.Greater(t, middleware.StartLine, 0)
			if test.multiHandler {
				require.NotNil(t, providedRouteForHandler(t, nodes, edges, middleware.ID))
			}
			engine, err := querycompose.NewEngine(t.Context(), graph)
			require.NoError(t, err)
			policy := querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 4, MaxPaths: 10}, Profile: basetypes.FlowCall}
			forward, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
				Starts: []string{route.ID}, Targets: []string{sink.ID}, Direction: querypolicy.DirectionForward, Policy: policy,
			})
			require.NoError(t, err)
			require.NotNil(t, findQueryPath(forward.Paths, []string{route.ID, handler.ID, sink.ID}))
			reverse, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
				Starts: []string{sink.ID}, Targets: []string{route.ID}, Direction: querypolicy.DirectionReverse, Policy: policy,
			})
			require.NoError(t, err)
			require.NotNil(t, findQueryPath(reverse.Paths, []string{route.ID, handler.ID, sink.ID}))
			callees, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
				Starts: []string{sink.ID}, Targets: []string{leaf.ID}, Direction: querypolicy.DirectionForward, Policy: policy,
			})
			require.NoError(t, err)
			path := findQueryPath(callees.Paths, []string{sink.ID, leaf.ID})
			require.NotNil(t, path)
			require.NotEmpty(t, path.Edges[0].SourceFile)
			require.Greater(t, path.Edges[0].Line, 0)
			baseMethod := flowMethodByType(t, nodes, test.base, "process")
			implMethod := flowMethodByType(t, nodes, test.impl, "process")
			dispatch, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
				Starts: []string{baseMethod.ID}, Targets: []string{implMethod.ID}, Direction: querypolicy.DirectionForward,
				Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 1, MaxPaths: 4}, Profile: basetypes.FlowCall},
			})
			require.NoError(t, err)
			require.NotNil(t, findQueryPath(dispatch.Paths, []string{baseMethod.ID, implMethod.ID}))
		})
	}
}
func flowMethodByType(t *testing.T, nodes []*basetypes.Node, typeName, name string) *basetypes.Node {
	t.Helper()
	var candidates []string
	for _, node := range nodes {
		if node != nil && node.Name == name {
			candidates = append(candidates, string(node.Kind)+":"+node.TypeName+":"+node.QualName)
		}
		if node != nil && node.Kind == basetypes.KindMethod && node.Name == name && node.TypeName == typeName {
			return node
		}
	}
	t.Fatalf("method %s.%s not found; candidates=%v", typeName, name, candidates)
	return nil
}
func flowNodeByName(t *testing.T, nodes []*basetypes.Node, name string) *basetypes.Node {
	t.Helper()
	for _, node := range nodes {
		if node != nil && node.Name == name && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod) {
			return node
		}
	}
	t.Fatalf("callable %q not found", name)
	return nil
}
func providedRouteForHandler(t *testing.T, nodes []*basetypes.Node, edges []*basetypes.Edge, handlerID string) *basetypes.Node {
	t.Helper()
	nodesByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			nodesByID[node.ID] = node
		}
	}
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeProvides && edge.From == handlerID {
			if route := nodesByID[edge.To]; route != nil && (route.Kind == basetypes.KindEvent || route.Kind == basetypes.KindContract) {
				return route
			}
		}
	}
	t.Fatalf("route provided by %q not found", handlerID)
	return nil
}
