package indexer_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestFullValueFlowLanguageBaseline records actual source behavior for the other ten language adapters.
func TestFullValueFlowLanguageBaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping ten-language real source indexing baseline in short mode")
	}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) { runLanguageBaselines(t, backend) })
	}
}

type languageBaseline struct {
	language, backend string
	nodes             []*basetypes.Node
	engine            *traverse.Engine
}

// runLanguageBaselines separates source indexing from individual mechanism assertions.
func runLanguageBaselines(t *testing.T, backend string) {
	t.Helper()
	for _, language := range []string{"javascript", "typescript", "python", "php", "java", "kotlin", "csharp", "c", "cpp", "rust"} {
		t.Run(language, func(t *testing.T) { runLanguageBaseline(t, language, backend) })
	}
}

// runLanguageBaseline indexes one real fixture before running isolated source cases.
func runLanguageBaseline(t *testing.T, language, backend string) {
	runLanguageCases(t, language, backend, languageBaselineCases(language))
}

// TestFullValueFlowGoConditionalReferences checks native pointer joins through the shared matrix.
func TestFullValueFlowGoConditionalReferences(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real Go conditional reference indexing in short mode")
	}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			runLanguageCases(t, basetypes.LanguageGo, backend, []string{"reference_keep", "reference_new", "reference_distinct", "reference_call", "reference_call_before", "reference_nested_call", "reference_nested_before", "copy_keep", "copy_new", "copy_isolation", "callback_returned", "callback_returned_isolation", "callback_capture", "callback_capture_isolation"})
		})
	}
}

// runLanguageCases shares actual indexing and query assertions for explicit native cases.
func runLanguageCases(t *testing.T, language, backend string, cases []string) {
	t.Helper()
	store := routeRegistrationStore(t, backend)
	options := pipeline.FullValueFlowOptions()
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	idx, err := indexer.New(store, registry, cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/"+language))
	require.NoError(t, err)
	require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	if testObservationsEnabled() {
		nodesJSON, err := json.Marshal(nodes)
		require.NoError(t, err)
		t.Logf("FULL_VALUE_LANGUAGE_NODES language=%s nodes=%s", language, nodesJSON)
	}
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	if language == basetypes.LanguageKotlin {
		assertKotlinFactoryIdentity(t, nodes, edges)
	}
	if testObservationsEnabled() {
		edgesJSON, err := json.Marshal(edges)
		require.NoError(t, err)
		t.Logf("FULL_VALUE_LANGUAGE_EDGES language=%s edges=%s", language, edgesJSON)
	}
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	fixture := languageBaseline{language: language, backend: backend, nodes: nodes, engine: engine}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) { fixture.runCase(t, name) })
	}
}

// assertKotlinFactoryIdentity distinguishes catalog prelude evidence from an explicit import.
func assertKotlinFactoryIdentity(t *testing.T, nodes []*basetypes.Node, edges []*basetypes.Edge) {
	t.Helper()
	caller := ""
	for _, node := range nodes {
		if node.Kind == basetypes.KindFunction && node.Name == "factory_default" {
			caller = node.ID
		}
	}
	require.NotEmpty(t, caller)
	var calls []*basetypes.Edge
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeCalls && edge.From == caller {
			calls = append(calls, edge)
		}
	}
	require.Len(t, calls, 1)
	callee := basetypes.ToNodeFromID(calls[0].To)
	require.Equal(t, basetypes.SystemLayerStdlib, callee.SystemLayer)
	require.Equal(t, "kotlin", callee.PkgName)
	require.Equal(t, "arrayOf", callee.Name)
	require.NotZero(t, calls[0].ResolutionEvidence&basetypes.EvidenceSystemCatalog)
	require.Zero(t, calls[0].ResolutionEvidence&basetypes.EvidenceExplicitImport)
}

// languageBaselineCases keeps the common gate and language-specific mechanism scope explicit.
func languageBaselineCases(language string) []string {
	conditional := map[string]bool{basetypes.LanguageJavaScript: true, basetypes.LanguageTypeScript: true, basetypes.LanguagePython: true, basetypes.LanguageJava: true, basetypes.LanguageKotlin: true, basetypes.LanguageCSharp: true, basetypes.LanguagePHP: true}
	cases := []string{"field_same", "field_distinct", "cross_field", "call_isolation", "cross_overwrite"}
	if language == basetypes.LanguageJava || language == basetypes.LanguageCSharp || language == basetypes.LanguageCpp || language == basetypes.LanguageRust || language == basetypes.LanguageC || language == basetypes.LanguagePHP {
		cases = append(cases, "async_callback", "async_callback_isolation")
	}
	if language == basetypes.LanguagePHP {
		cases = append(cases, "fiber_unstarted", "fiber_start_result", "fiber_overwrite")
		cases = append(cases, "async_schedule", "async_schedule_isolation", "async_schedule_overwrite")
	}
	switch language {
	case basetypes.LanguageJavaScript, basetypes.LanguageTypeScript, basetypes.LanguagePython, basetypes.LanguageCSharp, basetypes.LanguageJava:
		cases = append(cases, "async_schedule", "async_schedule_isolation", "async_schedule_overwrite")
	}
	switch language {
	case basetypes.LanguageJavaScript, basetypes.LanguageTypeScript, basetypes.LanguagePython, basetypes.LanguagePHP:
		cases = append(cases, "object_initializer", "array_initializer", "array_initializer_distinct", "initializer_call", "initializer_call_isolation")
	}
	switch language {
	case basetypes.LanguageJavaScript, basetypes.LanguageTypeScript, basetypes.LanguagePython, basetypes.LanguageCSharp, basetypes.LanguageRust, basetypes.LanguageKotlin:
		cases = append(cases, "async_await", "async_wrapper", "async_isolation", "async_unused", "async_stored", "async_stored_isolation")
	}
	if language == basetypes.LanguageJavaScript || language == basetypes.LanguageTypeScript || language == basetypes.LanguagePython || language == basetypes.LanguageCSharp || language == basetypes.LanguageRust {
		cases = append(cases, "async_task", "async_task_isolation", "async_task_overwrite")
	}
	if language == basetypes.LanguagePython {
		cases = append(cases, "container_alias", "container_typed_distinct", "container_overwrite")
	}
	if language == basetypes.LanguageKotlin {
		cases = append(cases, "array_same", "indexer_distinct_candidate", "array_alias", "array_unknown_write", "array_unknown_read", "indexer_weak_overwrite", "indexed_call", "indexer_call_distinct_candidate")
	}
	if language == basetypes.LanguageKotlin || language == basetypes.LanguageCSharp || language == basetypes.LanguageCpp {
		cases = append(cases, "indexer_unconfirmed")
	}
	if language == basetypes.LanguagePHP {
		cases = append(cases, "array_copy", "array_copy_isolation", "array_key_coercion", "array_key_distinct")
	}
	if language == basetypes.LanguageJava || language == basetypes.LanguageCSharp || language == basetypes.LanguageC || language == basetypes.LanguageCpp {
		cases = append(cases, "array_same", "array_distinct", "array_alias", "array_overwrite", "array_initializer", "array_initializer_distinct", "array_unknown_write", "array_unknown_read", "initializer_call", "initializer_call_isolation")
	}
	if language == basetypes.LanguageRust {
		cases = append(cases, "array_same", "array_distinct", "array_alias", "array_overwrite", "array_initializer", "array_initializer_distinct", "array_copy", "array_copy_isolation", "array_repeat", "array_unknown_write", "array_unknown_read", "initializer_call", "initializer_call_isolation")
	}
	if language == basetypes.LanguageC || language == basetypes.LanguageCpp {
		cases = append(cases, "array_radix", "array_radix_distinct")
	}
	if language == basetypes.LanguageC {
		cases = append(cases, "array_designated")
	}
	if language == basetypes.LanguageCpp {
		cases = append(cases, "array_reference", "field_copy", "field_copy_isolation", "field_reference", "field_reference_assign")
	}
	if conditional[language] || language == basetypes.LanguageRust || language == basetypes.LanguageC || language == basetypes.LanguageCpp {
		cases = append(cases, "reference_keep", "reference_new", "reference_distinct", "reference_call", "reference_call_before", "reference_nested_call", "reference_nested_before")
	}
	if language == basetypes.LanguagePHP || language == basetypes.LanguageC || language == basetypes.LanguageCpp || language == basetypes.LanguageRust {
		cases = append(cases, "copy_keep", "copy_new", "copy_isolation")
	}
	if language == basetypes.LanguageKotlin {
		cases = append(cases, "factory_same", "factory_uncertain", "factory_shadow", "factory_integer", "factory_isolation", "factory_default")
	}
	return append(cases, "callback_same", "callback_unused", "callback_returned", "callback_returned_isolation", "callback_capture", "callback_capture_isolation")
}

// TestFullValueFlowCapturedTiming checks actual writes after closure creation across native adapters.
func TestFullValueFlowCapturedTiming(t *testing.T) {
	// This deterministic cross-language test is a release correctness gate and remains enabled in short mode.
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			for _, language := range []string{basetypes.LanguageGo, basetypes.LanguageJavaScript, basetypes.LanguagePython, basetypes.LanguageTypeScript, basetypes.LanguagePHP, basetypes.LanguageKotlin, basetypes.LanguageCSharp} {
				t.Run(language, func(t *testing.T) {
					runLanguageCases(t, language, backend, []string{"callback_capture_write", "callback_capture_local", "callback_capture_local_isolation"})
				})
			}
			for _, language := range []string{basetypes.LanguageJava, basetypes.LanguageCpp, basetypes.LanguageRust, basetypes.LanguageC} {
				t.Run(language, func(t *testing.T) {
					runLanguageCases(t, language, backend, []string{"callback_capture_local", "callback_capture_local_isolation"})
				})
			}
		})
	}
}

// runCase checks both directions independently and logs evidence before any assertion can stop the case.
func (fixture languageBaseline) runCase(t *testing.T, name string) {
	t.Helper()
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		t.Run(string(direction), func(t *testing.T) { fixture.runDirection(t, name, direction) })
	}
}

// runDirection checks one exact endpoint pair, retaining failures as machine-readable observations.
func (fixture languageBaseline) runDirection(t *testing.T, name string, direction querypolicy.Direction) {
	t.Helper()
	source := languageBaselineEndpoint(t, fixture.nodes, name+"Input", true)
	target := languageBaselineEndpoint(t, fixture.nodes, name+"Out", false)
	request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
		Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true,
			Scope:  querypolicy.GraphScope{WorkspaceID: source.WorkspaceID, RepoPrefix: source.RepoPrefix, ProjectID: source.ProjectID, ScopeID: source.ScopeID},
			Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxFanout: 32, MaxCandidates: 64}}}
	if direction == querypolicy.DirectionReverse {
		request.Starts, request.Targets = request.Targets, request.Starts
	}
	result, err := fixture.engine.QueryContext(t.Context(), request)
	require.NoError(t, err)
	if testObservationsEnabled() {
		encoded, err := json.Marshal(map[string]any{"language": fixture.language, "backend": fixture.backend, "case": name, "direction": direction, "request": request, "result": result, "signatures": fullValueBaselineSignatures(result)})
		require.NoError(t, err)
		t.Logf("FULL_VALUE_LANGUAGE=%s", encoded)
	}
	if fixture.language == basetypes.LanguageJava && name == "reference_nested_call" {
		require.False(t, result.Truncated, "nested reference must fit the unchanged query budget")
		require.Empty(t, result.Gaps, "literal field definitions must close native losses without file-wide pollution")
	}
	switch name {
	case "async_schedule", "async_callback":
		require.NotEmpty(t, result.Paths)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
			communication := false
			for _, edge := range path.Edges {
				communication = communication || edge.Meta[basetypes.MetaValueAssumption] == basetypes.ValueAssumptionAsync
			}
			require.True(t, communication, "task payload requires an actual communication contract")
		}
	case "reference_keep", "reference_new", "reference_call", "reference_nested_call", "copy_keep", "copy_new", "factory_same", "factory_uncertain", "factory_integer", "factory_default":
		require.NotEmpty(t, result.Paths)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof, "conditional reference joins require candidate evidence")
		}
	case "async_await", "async_wrapper", "async_stored", "async_task":
		require.NotEmpty(t, result.Paths)
		for _, path := range result.Paths {
			bound := false
			for _, edge := range path.Edges {
				bound = bound || edge.Kind == basetypes.EdgeReturnsTo && edge.Meta[basetypes.MetaReturnsToCall] == true && edge.SourceCol > 0 && edge.SourceFile != ""
			}
			require.True(t, bound, "awaited values require an actual call-result binding")
		}
	case "field_same", "cross_field", "object_initializer", "array_initializer", "container_alias", "initializer_call", "array_copy", "array_key_coercion", "callback_same", "callback_returned", "callback_capture", "callback_capture_write", "callback_capture_local", "array_same", "array_alias", "array_unknown_write", "array_unknown_read", "array_repeat", "array_reference", "field_copy", "field_reference", "array_radix", "array_designated", "indexer_weak_overwrite", "indexed_call", "indexer_distinct_candidate", "indexer_call_distinct_candidate", "indexer_unconfirmed":
		require.NotEmpty(t, result.Paths)
	default:
		require.Empty(t, result.Paths)
	}
	if strings.HasPrefix(name, "indexer_") || name == "indexed_call" {
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
			protocol := false
			for _, edge := range path.Edges {
				protocol = protocol || edge.Meta[basetypes.MetaValueAssumption] == basetypes.ValueAssumptionContainerProtocol
			}
			require.True(t, protocol, "unconfirmed storage must retain its protocol assumption")
		}
	}
}

// languageBaselineEndpoint selects actual language-owned parameter or local declaration nodes.
func languageBaselineEndpoint(t *testing.T, nodes []*basetypes.Node, name string, parameter bool) *basetypes.Node {
	t.Helper()
	var selected []*basetypes.Node
	var variables []*basetypes.Node
	for _, node := range nodes {
		if strings.TrimPrefix(node.Name, "$") != name {
			continue
		}
		if parameter && node.Kind == basetypes.KindParam || !parameter && node.Kind == basetypes.KindLocal {
			selected = append(selected, node)
		}
		if !parameter && node.Kind == basetypes.KindVariable {
			variables = append(variables, node)
		}
	}
	if !parameter && len(selected) == 0 {
		selected = variables
	}
	require.Len(t, selected, 1, "endpoint %s", name)
	return selected[0]
}
