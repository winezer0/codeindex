package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

// executionEngine creates a native scanner with deterministic isolated text and graph evidence.
func executionEngine(t *testing.T) (*Engine, *rule.RuleSet) {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("Source\nSink\n"), 0o600))
	graph := graph_memory.New()
	source := basetypes.ToNode{IsResolved: true, Name: "Source", QualName: "app.Source", FilePath: "main.go", StartLine: 1, Language: basetypes.LanguageGo}
	sink := basetypes.ToNode{IsResolved: true, Name: "Sink", QualName: "app.Sink", FilePath: "main.go", StartLine: 2, Language: basetypes.LanguageGo}
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: source.ToNodeID(), Name: source.Name, QualName: source.QualName, Kind: basetypes.KindFunction, FilePath: source.FilePath, Language: source.Language, StartLine: 1, EndLine: 1},
		{ID: sink.ToNodeID(), Name: sink.Name, QualName: sink.QualName, Kind: basetypes.KindFunction, FilePath: sink.FilePath, Language: sink.Language, StartLine: 2, EndLine: 2},
	}, []*basetypes.Edge{{From: source.ToNodeID(), To: sink.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}))
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: graph})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	rules := &rule.RuleSet{Rules: []rule.Rule{
		{ID: "call", Name: "call", Description: "call evidence", Locate: rule.LocateNode, Mode: rule.ModeCF, Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection, Verify: evidencekind.Call, Sources: []string{"Source"}, Sinks: []string{"Sink"}},
		{ID: "text", Name: "text", Description: "text evidence", Locate: rule.LocateCode, Mode: rule.ModeNone, Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection, Verify: evidencekind.Call, Sinks: []string{"Sink"}},
	}}
	config := NewEngineConfig()
	config.SourceRoot = root
	return New(Resources{Session: owner}, rules, config), rules
}

// TestNativeEngineExecutionAPIs checks public execution methods against the same native owner.
func TestNativeEngineExecutionAPIs(t *testing.T) {
	e, original := executionEngine(t)
	original.Rules[0].Sources[0] = "ChangedAfterConstruction"
	require.Equal(t, "Source", e.rules.Rules[0].Sources[0])
	require.NotNil(t, e.Session())
	require.NotEmpty(t, e.SourceRoot())
	all, diagnostics, err := e.RunWithDiagnostics(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 2)
	require.Equal(t, 1, diagnostics.ScannedFiles)
	for _, run := range []func() (int, error){
		func() (int, error) { values, err := e.Run(); return len(values), err },
		func() (int, error) { values, err := e.RunWithContext(t.Context()); return len(values), err },
	} {
		count, err := run()
		require.NoError(t, err)
		require.Equal(t, 2, count)
	}
	cf, err := e.RunByRuleTypes(rule.ModeCF)
	require.NoError(t, err)
	require.Len(t, cf, 1)
	require.Equal(t, "Source -> Sink (1 hops)", cf[0].Message)
	text, err := e.RunByRuleTypesWithContext(t.Context(), rule.ModeNone)
	require.NoError(t, err)
	require.Len(t, text, 1)
	require.Equal(t, "Sink", text[0].MatchedText)
	selected, err := e.RunRuleModes(t.Context(), RuleRunOptions{Modes: []rule.RuleMode{rule.ModeCF}, ContinueOnError: true})
	require.NoError(t, err)
	require.Equal(t, cf, selected)
	require.NoError(t, e.Session().WithService(t.Context(), func(*queryserv.Service) error { return nil }))
}

// TestNativeEngineFrozenPlan retains rule identity, source accounting and source-change failures.
func TestNativeEngineFrozenPlan(t *testing.T) {
	for _, scenario := range []string{"complete", "changed", "canceled", "missing_rule", "not_applicable", "missing_session"} {
		t.Run(scenario, func(t *testing.T) {
			e, _ := executionEngine(t)
			frozen, err := e.BuildPlan(t.Context(), PlanInput{Modes: []rule.RuleMode{rule.ModeCF, rule.ModeNone}, Targets: []plan.Target{{Path: "main.go", Language: basetypes.LanguageGo}}})
			require.NoError(t, err)
			ctx := t.Context()
			switch scenario {
			case "changed":
				require.NoError(t, os.WriteFile(filepath.Join(e.SourceRoot(), "main.go"), []byte("Changed\n"), 0o600))
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "missing_rule":
				e.rules.Rules = nil
			case "not_applicable":
				frozen.Files = nil
			case "missing_session":
				e.resources.Session = nil
			}
			report, err := e.ExecutePlan(ctx, frozen)
			require.NotNil(t, report)
			require.Equal(t, frozen.Digest, report.PlanDigest)
			require.Len(t, report.Rules, 2)
			switch scenario {
			case "complete":
				require.NoError(t, err)
				require.Len(t, report.Findings, 2)
				require.Equal(t, 1, report.TextSearch.ScannedFiles)
				for _, item := range report.Rules {
					require.Equal(t, ExecutionCompleted, item.Status)
				}
			case "not_applicable":
				require.NoError(t, err)
				for _, item := range report.Rules {
					require.Equal(t, ExecutionNotApplicable, item.Status)
				}
			case "canceled":
				require.Error(t, err)
				require.ErrorIs(t, err, context.Canceled)
				for _, item := range report.Rules {
					require.Equal(t, ExecutionCancelled, item.Status)
				}
			case "missing_rule":
				require.Error(t, err)
				for _, item := range report.Failures {
					require.Equal(t, ruleMissingCode, item.Code)
				}
			default:
				require.Error(t, err)
				require.NotEmpty(t, report.Failures)
			}
		})
	}
}

// TestNativeEngineInvalidExecution exposes invalid owners, rules and cancellation consistently.
func TestNativeEngineInvalidExecution(t *testing.T) {
	e, _ := executionEngine(t)
	_, err := e.RunWithContext(nil)
	require.EqualError(t, err, "scanengine: context is required")
	_, err = e.BuildPlan(nil, PlanInput{})
	require.EqualError(t, err, "scanengine: context is required")
	_, err = e.ExecutePlan(t.Context(), nil)
	require.EqualError(t, err, "scanengine: scan plan is required")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = e.RunWithContext(ctx)
	require.ErrorIs(t, err, context.Canceled)
	e.resources.Session = nil
	require.EqualError(t, e.ValidateModes(rule.ModeCF), "scanengine: shared query session is required for call mode")
	var absent *Engine
	require.Nil(t, absent.Session())
	_, err = absent.RunWithContext(t.Context())
	require.EqualError(t, err, "scanengine: engine is required")
}
