package indexer

import (
	"runtime"
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestDefaultConfigUsesLogicalCPUCount verifies the zero default delegates to runtime CPU detection.
func TestDefaultConfigUsesLogicalCPUCount(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.MaxWorkers != 0 {
		t.Fatalf("default MaxWorkers = %d, want 0", cfg.MaxWorkers)
	}
	if got := workerCount(cfg.MaxWorkers); got != runtime.NumCPU() {
		t.Fatalf("default worker count = %d, want %d", got, runtime.NumCPU())
	}
}

// TestApplyFullValueFlowCandidatesPreservesScopedIDs verifies parser-local candidate conversion.
func TestApplyFullValueFlowCandidatesPreservesScopedIDs(t *testing.T) {
	arity := basetypes.ExactArity(2)
	id := (basetypes.ToNode{
		Name: "Run", FilePath: "pkg/run.go", NodeKind: basetypes.KindFunction,
		StartLine: 3, StartCol: 1, Language: basetypes.LanguageGo, QualName: "pkg.Run", ScopeID: "scope", ArgCount: &arity,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectID: "project", IsResolved: true,
	}).ToNodeID()
	cfg := ApplyFullValueFlowCandidates(DefaultConfig(), []string{id})
	if len(cfg.FullValueFlowCandidates) != 1 || !cfg.ParserOptions.StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatalf("candidate config = %#v", cfg)
	}
	if cfg.FullValueFlowCandidates[0] != id || cfg.ParserOptions.FullValueFlowCandidates[0] != id {
		t.Fatalf("native callable identity changed: config=%v parser=%v want=%s", cfg.FullValueFlowCandidates, cfg.ParserOptions.FullValueFlowCandidates, id)
	}
}

// TestApplyFullValueFlowCandidatesPreservesParserOptions verifies incremental option updates.
func TestApplyFullValueFlowCandidatesPreservesParserOptions(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.ExtractOptions{
		DisabledStages:          map[pipeline.StageID]bool{pipeline.StageContracts: true},
		EnabledStages:           map[pipeline.StageID]bool{pipeline.StageStructuralFacts: true},
		MaxFullValueFlowEdges:   17,
		FullValueFlowCandidates: []string{"old"},
	}
	updated := ApplyFullValueFlowCandidates(cfg, []string{"new"})
	if !updated.ParserOptions.DisabledStages[pipeline.StageContracts] ||
		!updated.ParserOptions.EnabledStages[pipeline.StageStructuralFacts] ||
		!updated.ParserOptions.StageEnabled(pipeline.StageFullValueFlow) ||
		updated.ParserOptions.MaxFullValueFlowEdges != 17 {
		t.Fatalf("parser options were not preserved: %#v", updated.ParserOptions)
	}
	if len(updated.ParserOptions.FullValueFlowCandidates) != 1 || updated.ParserOptions.FullValueFlowCandidates[0] == "old" {
		t.Fatalf("candidate options = %#v", updated.ParserOptions.FullValueFlowCandidates)
	}
}
