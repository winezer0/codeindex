package indexer

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestApplyFullValueFlowCandidatesPreservesScopedIDs verifies parser-local candidate conversion.
func TestApplyFullValueFlowCandidatesPreservesScopedIDs(t *testing.T) {
	id := (basetypes.ToNode{
		Name: "Run", FilePath: "pkg/run.go", NodeKind: basetypes.KindFunction,
		StartLine: 3, StartCol: 1, Language: basetypes.LanguageGo,
		RepoPrefix: "repo", WorkspaceID: "workspace", ProjectID: "project", IsResolved: true,
	}).ToNodeID()
	cfg := ApplyFullValueFlowCandidates(DefaultConfig(), []string{id})
	if len(cfg.FullValueFlowCandidates) != 1 || !cfg.ParserOptions.StageEnabled(pipeline.StageValueFlow) {
		t.Fatalf("candidate config = %#v", cfg)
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
		!updated.ParserOptions.StageEnabled(pipeline.StageValueFlow) ||
		updated.ParserOptions.MaxFullValueFlowEdges != 17 {
		t.Fatalf("parser options were not preserved: %#v", updated.ParserOptions)
	}
	if len(updated.ParserOptions.FullValueFlowCandidates) != 1 || updated.ParserOptions.FullValueFlowCandidates[0] == "old" {
		t.Fatalf("candidate options = %#v", updated.ParserOptions.FullValueFlowCandidates)
	}
}
