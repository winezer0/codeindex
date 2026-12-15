package valueflow_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/indexprep/valueflow"
	"github.com/winezer0/codeindex/ruleengine/engine"
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

type observedProducer struct {
	t      *testing.T
	root   string
	driver string
	calls  int
}

// Produce verifies bounded discovery and real complex argument facts before publication.
func (producer *observedProducer) Produce(ctx context.Context, request enrichment.BuildRequest) (*graphquery.EnrichedFactSet, error) {
	producer.calls++
	var selected bool
	for _, candidate := range request.Candidates {
		selected = selected || candidate.FunctionID == producer.driver
	}
	require.True(producer.t, selected, "upgrade omitted Driver: %+v", request.Candidates)
	facts, err := (valueflow.Producer{Root: producer.root}).Produce(ctx, request)
	if err != nil {
		return facts, err
	}
	var sinkArgument bool
	for _, edge := range facts.Edges {
		binding := basetypes.DataflowFactFromEdge(edge)
		sinkArgument = sinkArgument || edge.Kind == basetypes.EdgeArgOf && binding.HasArgIndex && binding.ArgIndex == 1 &&
			strings.Contains(edge.From, "::[complex]::[") && strings.Contains(edge.To, "[Sink]")
	}
	require.True(producer.t, sinkArgument, "candidate extraction omitted complex -> Sink argument")
	return facts, nil
}

// TestNativeSQLiteUpgradeRetries preserves the former application matcher lifecycle using native owners.
// Real publication and parser identity are release correctness gates and remain enabled in short mode.
func TestNativeSQLiteUpgradeRetries(t *testing.T) {
	root := t.TempDir()
	copyPreparationFixture(t, root, "search", "main.go", false)
	basePath := filepath.Join(t.TempDir(), "base.sqlite")
	_, err := indexprep.Generate(t.Context(), fixtureIndexRequest(root, basePath, nil))
	require.NoError(t, err)
	base := openProvider(t, basePath)
	driver := benchmarkCallable(t, base, "Driver")
	source, err := queryserv.NewPublishSource(base)
	require.NoError(t, err)
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: source, Closer: source})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	store, err := queryserv.NewEnhancementStore(owner, source)
	require.NoError(t, err)
	producer := &observedProducer{t: t, root: root, driver: driver.ID}
	coordinator, err := enrichment.NewCoordinator(store, producer)
	require.NoError(t, err)
	current := rule.Rule{Name: "source-to-sink", Description: "Native upgrade regression", ConfirmationKind: evidencekind.Data,
		Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection, Locate: rule.LocateNode, Mode: rule.ModeTF,
		Sources: []string{"Source"}, Sinks: []string{"Sink"}}
	config := engine.NewEngineConfig()
	config.ExpansionBudget.Enabled = true
	config.SourceRoot, config.MaxTaintDepth = root, 8
	findings, err := engine.New(engine.Resources{Session: owner, Enhancement: coordinator}, &rule.RuleSet{Rules: []rule.Rule{current}}, config).RunWithContext(t.Context())
	require.NoError(t, err)
	require.Len(t, findings, 1)
	require.NotEmpty(t, findings[0].Path)
	require.Equal(t, 1, producer.calls)
}
