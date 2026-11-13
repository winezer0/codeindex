package flowhttp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/enrichment"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

// TestFullValueFlowNativeHTTPMatrix exercises native facts through the actual flow HTTP route.
func TestFullValueFlowNativeHTTPMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping eleven-language real SQLite overlay and HTTP acceptance in short mode")
	}
	for _, language := range []string{"go", "javascript", "typescript", "python", "php", "java", "kotlin", "csharp", "c", "cpp", "rust"} {
		t.Run(language, func(t *testing.T) { runNativeFlowHTTP(t, language) })
	}
}

// runNativeFlowHTTP prepares real source files once and checks separate bound and isolated values.
func runNativeFlowHTTP(t *testing.T, language string) {
	t.Helper()
	root := t.TempDir()
	fixtures := filepath.Join("..", "..", "..", "..", "..", "vulndemo", "others", "full-value-flow", language)
	files, err := os.ReadDir(fixtures)
	require.NoError(t, err)
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(fixtures, file.Name()))
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(filepath.Join(root, file.Name()), data, 0o600))
	}
	preparer, err := graphadapter.NewLocalPreparer()
	require.NoError(t, err)
	prepared, err := preparer.Prepare(t.Context(), root, false)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })
	cases := []string{"field_same", "field_distinct", "callback_parameter", "callback_parameter_isolated",
		"callback_returned", "callback_returned_isolation", "callback_capture", "callback_capture_isolation",
		"callback_capture_local", "callback_capture_local_isolation"}
	if language == "java" || language == "csharp" || language == "cpp" || language == "rust" || language == "c" || language == "php" {
		cases = append(cases, "async_callback", "async_callback_isolation")
	}
	if language == "php" {
		cases = append(cases, "fiber_unstarted", "fiber_start_result", "fiber_overwrite")
	}
	if language == "javascript" || language == "typescript" || language == "python" || language == "csharp" || language == "java" || language == "php" {
		cases = append(cases, "async_schedule", "async_schedule_isolation", "async_schedule_overwrite")
	}
	if language != "java" && language != "cpp" && language != "rust" && language != "c" {
		cases = append(cases, "callback_capture_write")
	}
	if nativeConditionalFile(language) != "" {
		cases = append(cases, "reference_keep", "reference_new", "reference_distinct", "reference_call", "reference_call_before", "reference_nested_call", "reference_nested_before")
	}
	if _, err := os.Stat(filepath.Join(root, "async."+nativeAsyncExtension(language))); err == nil {
		cases = append(cases, "async_stored", "async_stored_isolation")
		if language != "kotlin" {
			cases = append(cases, "async_task", "async_task_isolation", "async_task_overwrite")
		}
	} else {
		require.True(t, os.IsNotExist(err), "%v", err)
	}
	var candidates []enrichment.FullValueFlowCandidate
	for _, name := range cases {
		owner := nativeFlowHTTPNode(t, prepared.Queries, name)
		candidates = append(candidates, enrichment.FullValueFlowCandidate{FilePath: owner.FilePath, FunctionID: owner.ID, Language: owner.Language})
	}
	require.NoError(t, prepared.Enhancement.UpgradeFullValueFlow(t.Context(), candidates))
	state := newWorkspaceState(workspace.Dependencies{})
	state = testWorkspaceState(t, workspace.Connection{Root: root, Index: prepared})
	if language == "go" {
		from := []string{nativeFlowHTTPNode(t, prepared.Queries, "field_sameInput").ID, nativeFlowHTTPNode(t, prepared.Queries, "field_distinctInput").ID}
		to := []string{nativeFlowHTTPNode(t, prepared.Queries, "field_sameOut").ID, nativeFlowHTTPNode(t, prepared.Queries, "field_distinctOut").ID}
		options := toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 16, Limit: 8}
		multiple := assertConsumerPairParity(t, state, toolscontract.FlowPathRequest{SourceIDs: from, TargetIDs: to, FlowQueryOptions: options})
		require.Len(t, multiple.Pairs, 4)
		assertConsumerNeighborhoodParity(t, state, toolscontract.FlowNeighborhoodRequest{RootIDs: to,
			Direction: toolscontract.FlowDirectionReverse, FlowQueryOptions: options})
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			source := nativeFlowHTTPNode(t, prepared.Queries, name+"Input")
			target := nativeFlowHTTPNode(t, prepared.Queries, name+"Out")
			response := productionFlowHTTP(t, state, flowSearchRequest{FromIDs: []string{source.ID}, ToIDs: []string{target.ID}, Depth: 16, MaxPaths: 8, IncludeDataFlow: true})
			if language == "go" && (name == "field_same" || name == "field_distinct") {
				request := toolscontract.FlowPathRequest{SourceIDs: []string{source.ID}, TargetIDs: []string{target.ID},
					FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 16, Limit: 8}}
				assertConsumerPairParity(t, state, request)
				assertConsumerNeighborhoodParity(t, state, toolscontract.FlowNeighborhoodRequest{RootIDs: request.SourceIDs,
					Direction: toolscontract.FlowDirectionForward, FlowQueryOptions: request.FlowQueryOptions})
				assertConsumerNeighborhoodParity(t, state, toolscontract.FlowNeighborhoodRequest{RootIDs: request.TargetIDs,
					Direction: toolscontract.FlowDirectionReverse, FlowQueryOptions: request.FlowQueryOptions})
				request.ScanBudget, request.MaxNodes, request.MaxStates = 1, 1, 1
				bounded := assertConsumerPairParity(t, state, request)
				require.True(t, bounded.Truncated, "tiny shared budget must retain incompleteness")
			}
			positive := name == "field_same" || name == "callback_parameter" || name == "async_stored" || name == "async_task" || name == "async_schedule" || name == "async_callback" || name == "reference_keep" || name == "reference_new" || name == "reference_call" || name == "reference_nested_call" ||
				name == "callback_returned" || name == "callback_capture" || name == "callback_capture_local" || name == "callback_capture_write"
			if !positive {
				require.Empty(t, response.DataPaths)
				return
			}
			require.NotEmpty(t, response.DataPaths, "native flow response: %+v", response)
			for _, path := range response.DataPaths {
				require.Contains(t, []string{basetypes.ValueProofVerified, basetypes.ValueProofCandidate}, path.Classification)
				if strings.HasPrefix(name, "reference_") || strings.HasPrefix(name, "callback_capture") || name == "async_schedule" || name == "async_callback" {
					require.Equal(t, basetypes.ValueProofCandidate, path.Classification)
				}
				require.NotEmpty(t, path.Edges)
			}
			require.NotNil(t, response.PathCounts)
			require.Equal(t, len(response.DataPaths), response.PathCounts.Verified+response.PathCounts.Candidate)
		})
	}
}

// nativeConditionalFile identifies actual conditional-reference fixtures included in this native gate.
func nativeConditionalFile(language string) string {
	return map[string]string{"javascript": "conditional.js", "typescript": "conditional.ts", "python": "conditional.py", "java": "ConditionalFlow.java", "kotlin": "conditional.kt", "csharp": "ConditionalFlow.cs", "go": "conditional.go", "c": "conditional.c", "cpp": "conditional.cpp", "php": "conditional.php", "rust": "conditional.rs"}[language]
}

// nativeAsyncExtension maps only native-await fixture languages, without inferring runtime support.
func nativeAsyncExtension(language string) string {
	return map[string]string{"javascript": "js", "typescript": "ts", "python": "py", "csharp": "cs", "rust": "rs", "kotlin": "kt"}[language]
}

// nativeFlowHTTPNode selects a unique native declaration while retaining PHP's variable convention.
func nativeFlowHTTPNode(t *testing.T, owner *codequery.Session, name string) *graphview.Node {
	t.Helper()
	var nodes []toolscontract.NodeInfo
	err := owner.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		nodes, _, err = httpfixture.Nodes(t.Context(), service, toolscontract.NodeCatalogRequest{Text: name}, 100)
		return err
	})
	require.NoError(t, err)
	var selected, variables []*graphview.Node
	for _, node := range nodes {
		if strings.TrimPrefix(node.Name, "$") != name {
			continue
		}
		if node.Kind == basetypes.KindVariable {
			variables = append(variables, graphview.PresentNode(node))
		} else {
			selected = append(selected, graphview.PresentNode(node))
		}
	}
	if len(selected) == 0 {
		selected = variables
	}
	require.Len(t, selected, 1, name)
	return selected[0]
}
