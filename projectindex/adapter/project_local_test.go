package adapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	graphapp "github.com/winezer0/codeindex/projectindex"
	"github.com/winezer0/parser/pipeline"
)

// TestProjectPreparationStatistics detaches observed producer statistics and error paths.
func TestProjectPreparationStatistics(t *testing.T) {
	if got := projectPreparationDiagnostics(indexprep.Result{}); got.Files != 0 || got.Languages != nil {
		t.Fatalf("nil result: %+v", got)
	}
	native := &indexer.IndexResult{FileCount: 7, NodeCount: 40, EdgeCount: 50, FailedFiles: []string{"broken.go"}, SkippedFiles: 2, QuarantinedFiles: 1}
	result := indexprep.Result{Index: native, Worker: &indexprep.WorkerResourceUsage{Isolated: true, CPUPercent: 50,
		MemoryCommitLimitBytes: 8 << 30, GoMemorySoftLimitBytes: 3 << 30, PeakJobCommitBytes: 4 << 30}}
	got := projectPreparationDiagnostics(result)
	if got.Files != 7 || got.Nodes != 40 || got.Edges != 50 || got.FailedFiles[0] != "broken.go" || got.SkippedFiles != 2 || got.QuarantinedFiles != 1 {
		t.Fatalf("observations: %+v", got)
	}
	if got.Worker == nil || !got.Worker.Isolated || got.Worker.CPUPercent != 50 || got.Worker.MemoryCommitLimitBytes != 8<<30 || got.Worker.GoMemorySoftLimitBytes != 3<<30 || got.Worker.PeakJobCommitBytes != 4<<30 {
		t.Fatalf("worker resource usage: %+v", got.Worker)
	}
	native.FailedFiles[0] = "changed"
	if got.FailedFiles[0] != "broken.go" {
		t.Fatal("aliased mutable producer diagnostics")
	}
}

func TestGeneratorRequestPassesExclusionPatterns(t *testing.T) {
	patterns := []string{"node_modules/", "**/generated/**"}
	request := generatorRequest(graphapp.ProjectBuild{Root: t.TempDir(), ExcludePatterns: patterns, OverrideBuiltinExclusions: true})
	if len(request.IndexConfig.ExcludePatterns) != len(patterns) {
		t.Fatalf("index exclusion patterns = %v", request.IndexConfig.ExcludePatterns)
	}
	for index, pattern := range patterns {
		if request.IndexConfig.ExcludePatterns[index] != pattern {
			t.Fatalf("index exclusion patterns = %v", request.IndexConfig.ExcludePatterns)
		}
	}
	if !request.IndexConfig.OverrideBuiltinExclusions {
		t.Fatal("generator request dropped OverrideBuiltinExclusions")
	}
}

func TestGeneratorRequestMapsUnifiedDataflowModesToIndexCapabilities(t *testing.T) {
	basic := generatorRequest(graphapp.ProjectBuild{Root: t.TempDir(), DataflowMode: graphapp.DataflowModeBasic})
	if basic.IndexConfig.DisableValueFlow || basic.IndexConfig.ParserOptions.StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatalf("basic mode did not retain only the default value-flow stages: %+v", basic.IndexConfig)
	}
	off := generatorRequest(graphapp.ProjectBuild{Root: t.TempDir(), DataflowMode: graphapp.DataflowModeOff})
	if !off.IndexConfig.DisableValueFlow {
		t.Fatalf("off mode did not disable both value-flow stages: %+v", off.IndexConfig)
	}
	full := generatorRequest(graphapp.ProjectBuild{Root: t.TempDir(), DataflowMode: graphapp.DataflowModeFull})
	options := full.IndexConfig.ParserOptions
	if !options.StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatal("requested project build did not enable full value flow")
	}
	if options.MaxFullValueFlowEdges <= 0 || options.MaxFullValueFlowCandidates <= 0 || options.MaxFullValueFlowComplexity <= 0 || options.MaxFullValueFlowLoopDepth <= 0 {
		t.Fatalf("full value flow must use bounded build options: %+v", options)
	}
	legacy := generatorRequest(graphapp.ProjectBuild{Root: t.TempDir(), FullValueFlowEnabled: true})
	if !legacy.IndexConfig.ParserOptions.StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatal("legacy full-value-flow option did not map to full mode")
	}
}

func TestGeneratorRequestUsesTheEarlierTimeoutOwner(t *testing.T) {
	build := graphapp.ProjectBuild{Root: t.TempDir()}
	base := generatorRequestForContext(context.Background(), build)
	if base.Timeout != indexprep.DefaultTimeout {
		t.Fatalf("request without parent deadline uses timeout %s, want %s", base.Timeout, indexprep.DefaultTimeout)
	}

	short, cancelShort := context.WithTimeout(context.Background(), time.Minute)
	defer cancelShort()
	if got := generatorRequestForContext(short, build).Timeout; got != 0 {
		t.Fatalf("shorter parent deadline kept nested timeout %s", got)
	}

	long, cancelLong := context.WithTimeout(context.Background(), indexprep.DefaultTimeout+time.Minute)
	defer cancelLong()
	if got := generatorRequestForContext(long, build).Timeout; got != indexprep.DefaultTimeout {
		t.Fatalf("longer parent deadline replaced native timeout with %s", got)
	}
}

// TestReplaceAtomically verifies publication removes empty sidecars and backup files.
func TestReplaceAtomically(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "codeindex.sqlite")
	staged := filepath.Join(dir, "staged.sqlite")
	for path, content := range map[string]string{target: "old", target + "-wal": "", staged: "new"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := replaceAtomically(staged, target); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(target)
	if err != nil || string(content) != "new" {
		t.Fatalf("target = %q, %v", content, err)
	}
	for _, path := range []string{staged, target + "-wal", target + ".previous"} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("artifact %q remains: %v", path, err)
		}
	}
}

func TestReplaceAtomicallyPreservesTargetWithUncheckpointedWAL(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "codeindex.sqlite")
	staged := filepath.Join(dir, "staged.sqlite")
	for path, content := range map[string]string{target: "old", target + "-wal": "uncheckpointed", staged: "new"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := replaceAtomically(staged, target); err == nil {
		t.Fatal("publication accepted a target with uncheckpointed WAL data")
	}
	for path, want := range map[string]string{target: "old", target + "-wal": "uncheckpointed", staged: "new"} {
		content, err := os.ReadFile(path)
		if err != nil || string(content) != want {
			t.Fatalf("artifact %q = %q, %v; want %q", path, content, err, want)
		}
	}
}
