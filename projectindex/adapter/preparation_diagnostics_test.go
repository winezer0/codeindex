package adapter

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

// TestPreparationDiagnosticsPreservesNativeLoss verifies extraction errors survive the adapter boundary.
func TestPreparationDiagnosticsPreservesNativeLoss(t *testing.T) {
	if got := projectPreparationDiagnostics(indexprep.Result{}); !reflect.DeepEqual(got, graphdomain.PreparationDiagnostics{}) {
		t.Fatalf("nil result=%+v", got)
	}
	native := &indexer.IndexResult{FailedFiles: []string{"bad.go"}, QuarantinedFiles: 2, SkippedFiles: 3,
		Errors: []indexer.IndexError{{FilePath: "bad.go", Error: "parser failed"}}}
	got := projectPreparationDiagnostics(indexprep.Result{Index: native})
	want := graphdomain.PreparationDiagnostics{FailedFiles: []string{"bad.go"}, QuarantinedFiles: 2, SkippedFiles: 3,
		Errors: []graphdomain.PreparationError{{FilePath: "bad.go", Error: "parser failed"}}}
	native.FailedFiles[0], native.Errors[0].Error = "changed.go", "changed"
	if !reflect.DeepEqual(got, want) || !got.Incomplete() {
		t.Fatalf("diagnostics=%+v want=%+v", got, want)
	}
}
