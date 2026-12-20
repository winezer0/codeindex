package indexer

import (
	"runtime"
	"testing"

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
	if cfg.ParserOptions.StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatal("full value flow must be disabled by default")
	}
}

func TestFullValueFlowBuildOptionsEnableBoundedStage(t *testing.T) {
	options := FullValueFlowBuildOptions()
	if !options.StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatal("full value flow build options did not enable the stage")
	}
	if options.MaxFullValueFlowEdges <= 0 || options.MaxFullValueFlowCandidates <= 0 ||
		options.MaxFullValueFlowComplexity <= 0 || options.MaxFullValueFlowLoopDepth <= 0 {
		t.Fatalf("full value flow build options must be bounded: %+v", options)
	}
}

func TestDisableValueFlowOverridesParserStageOptions(t *testing.T) {
	config := DefaultConfig()
	config.DisableValueFlow = true
	config.ParserOptions = FullValueFlowBuildOptions()
	options := effectiveParserOptions(config)
	if options.StageEnabled(pipeline.StageBaseValueFlow) || options.StageEnabled(pipeline.StageFullValueFlow) {
		t.Fatalf("DisableValueFlow did not disable both stages: %+v", options)
	}
	if config.ParserOptions.StageEnabled(pipeline.StageFullValueFlow) == false {
		t.Fatal("normalization unexpectedly changed caller-owned parser options")
	}
}
