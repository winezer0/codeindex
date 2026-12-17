package indexer

import (
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestFullValueFlowCompletionStatusReflectsIndexQuality(t *testing.T) {
	if got := fullValueFlowCompletionStatus(nil, false); got != analysiscontract.FullValueFlowStatusDisabled {
		t.Fatalf("disabled status = %q", got)
	}
	complete := &IndexResult{Quality: QualitySummary{StageStatuses: map[basetypes.StageID]map[basetypes.StageStatus]int{
		basetypes.StageFullValueFlow: {basetypes.StageStatusSuccess: 3},
	}}}
	if got := fullValueFlowCompletionStatus(complete, true); got != analysiscontract.FullValueFlowStatusComplete {
		t.Fatalf("complete status = %q", got)
	}
	partial := &IndexResult{Quality: QualitySummary{StageStatuses: map[basetypes.StageID]map[basetypes.StageStatus]int{
		basetypes.StageFullValueFlow: {basetypes.StageStatusSuccess: 2, basetypes.StageStatusPartial: 1},
	}}}
	if got := fullValueFlowCompletionStatus(partial, true); got != analysiscontract.FullValueFlowStatusPartial {
		t.Fatalf("partial status = %q", got)
	}
	failed := &IndexResult{FailedFiles: []string{"broken.go"}}
	if got := fullValueFlowCompletionStatus(failed, true); got != analysiscontract.FullValueFlowStatusPartial {
		t.Fatalf("failed file status = %q", got)
	}
}
