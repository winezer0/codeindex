package indexer_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/ruleengine/builtin"
	"github.com/winezer0/codeindex/ruleengine/engine"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestStdlibJavaAuditInheritedBoundary preserves a real inherited-name uncertainty independently from direct controller calls.
func TestStdlibJavaAuditInheritedBoundary(t *testing.T) {
	root, err := testfixture.Path("others/stdlib-contract-audit/java")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				var controllerID, servletID string
				for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
					if !basetypes.IsCallableNodeKind(node.Kind) {
						continue
					}
					if node.Name == "command" {
						controllerID = node.ID
					}
					if node.Name == "doGet" {
						servletID = node.ID
					}
				}
				require.NotEmpty(t, controllerID)
				require.NotEmpty(t, servletID)
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				controller, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: controllerID, Depth: 1})
				require.NoError(t, err)
				var targets []string
				for _, node := range controller.Nodes {
					targets = append(targets, node.QualName)
				}
				require.Contains(t, targets, "java.lang.Runtime.exec")
				servlet, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: servletID, Depth: 1})
				require.NoError(t, err)
				var boundaries []string
				for _, node := range servlet.Nodes {
					require.NotEqual(t, "java.lang.Runtime.exec", node.QualName)
				}
				for _, boundary := range servlet.Boundaries {
					boundaries = append(boundaries, boundary.CallName)
				}
				require.Contains(t, boundaries, "getRuntime")
				require.Contains(t, boundaries, "exec")
				provider, ok := store.(graph_store.ContextReadSessionProvider)
				require.True(t, ok)
				session, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: provider})
				require.NoError(t, err)
				assertStdlibJavaRuleBoundary(t, session, root)
				require.NoError(t, session.Close())
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}

// assertStdlibJavaRuleBoundary traces exact rule matching and independently available source evidence.
func assertStdlibJavaRuleBoundary(t *testing.T, session *queryserv.Session, root string) {
	t.Helper()
	rules, err := builtin.Load("java")
	require.NoError(t, err)
	config := engine.NewEngineConfig()
	config.SourceRoot = root
	scanner := engine.New(engine.Resources{Session: session}, rules, config)
	plan, err := scanner.BuildRepositoryPlan(t.Context(), "builtin-java-command-injection-01")
	require.NoError(t, err)
	report, err := scanner.ExecutePlan(t.Context(), plan)
	require.NoError(t, err)
	require.Empty(t, report.Failures)
	require.Len(t, report.Rules, 1)
	require.Equal(t, engine.ExecutionCompleted, report.Rules[0].Status)
	owners := map[string]bool{}
	for _, finding := range report.Findings {
		for _, hop := range finding.Path {
			require.NotNil(t, hop.From)
			require.NotEqual(t, "CommandServlet.java", hop.From.FilePath)
			if hop.To != nil && hop.To.QualName == "java.lang.Runtime.exec" {
				require.Equal(t, "CommandController.java", hop.Edge.SourceFile)
				owners[hop.From.Name] = true
			}
		}
	}
	require.Equal(t, map[string]bool{"command": true, "fixedCommand": true}, owners)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	var reopened engine.ScanExecutionReport
	require.NoError(t, json.Unmarshal(encoded, &reopened))
	encodedAgain, err := json.Marshal(reopened)
	require.NoError(t, err)
	require.JSONEq(t, string(encoded), string(encodedAgain))
	require.NoError(t, session.WithService(t.Context(), func(service *queryserv.Service) error {
		operations, err := service.SourceOperations(context.Background(), toolscontract.SourceOperationsRequest{FilePath: "CommandServlet.java", AllowedPaths: []string{"CommandServlet.java"}})
		require.NoError(t, err)
		var retained bool
		for _, operation := range operations.Operations {
			if operation.Text == `Runtime.getRuntime().exec(new String[]{"sh", "-c", text})` {
				retained = operation.StartLine == 15 && operation.StartCol == 9 && operation.Owner.Type == "method_declaration" && operation.Owner.StartLine == 9 && operation.Owner.EndLine == 17
			}
		}
		require.True(t, retained, "unknown catalog identity must retain the actual operation and its source owner")
		return nil
	}))
}
