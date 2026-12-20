package indexprep

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// TestDefaultRequest preserves native defaults while making preparation limits explicit.
func TestDefaultRequest(t *testing.T) {
	want := indexer.DefaultConfig()
	want.MaxWorkers, want.ExcludeTests = 4, true
	got := DefaultRequest("source")
	if reflect.TypeOf(got.IndexConfig.BuildIdentityProvider) != reflect.TypeOf(want.BuildIdentityProvider) || got.IndexConfig.BuildIdentityProvider == nil {
		t.Fatal("preparation must retain the native build-identity provider")
	}
	// Runtime providers hold clocks and caches; compare their type above and configuration below.
	got.IndexConfig.BuildIdentityProvider, want.BuildIdentityProvider = nil, nil
	if got.Root != "source" || got.OutputPath != "" || got.Timeout != DefaultTimeout ||
		got.MaxSQLiteConnections != DefaultWorkerCount || got.SQLitePageCacheBytes != DefaultSQLitePageCacheBytes ||
		!reflect.DeepEqual(got.IndexConfig, want) {
		t.Fatalf("defaults=%+v", got)
	}
}

func TestPreparationTimeoutOwnership(t *testing.T) {
	root := t.TempDir()
	request := DefaultRequest(root)
	request.OutputPath = filepath.Join(root, "internal-timeout.sqlite")
	request.Timeout = time.Nanosecond
	_, err := Generate(t.Context(), request)
	if !errors.Is(err, ErrIndexTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("internal timeout error = %v, want ErrIndexTimeout and DeadlineExceeded", err)
	}
	// Generate writes to caller-owned output; production callers must pass a staging path and clean it on error.

	expired, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	request.Timeout = time.Hour
	_, err = Generate(expired, request)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrIndexTimeout) {
		t.Fatalf("caller timeout error = %v, want caller DeadlineExceeded only", err)
	}
}

// TestPreparationFailures rejects invalid/canceled requests before creating a database.
func TestPreparationFailures(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "source.go")
	if err := os.WriteFile(file, []byte("package sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name string
		ctx  context.Context
		root string
		want error
	}{
		{"nil context", nil, root, graph_store.ErrNilContext},
		{"canceled", canceled, root, context.Canceled},
		{"empty root", t.Context(), "", nil},
		{"file root", t.Context(), file, nil},
		{"missing root", t.Context(), filepath.Join(root, "missing"), os.ErrNotExist},
	} {
		t.Run(test.name, func(t *testing.T) {
			output := filepath.Join(root, test.name, DefaultFileName)
			request := DefaultRequest(test.root)
			request.OutputPath = output
			for _, run := range []func(context.Context, Request) (Result, error){Generate, Update} {
				result, err := run(test.ctx, request)
				if err == nil || test.want != nil && !errors.Is(err, test.want) || result.Path != "" || result.Index != nil {
					t.Fatalf("result=%+v error=%v want=%v", result, err, test.want)
				}
				if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("failed request created output: %v", err)
				}
			}
		})
	}
	if err := ValidateAnalysisContract(nil, file); !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatalf("nil validation=%v", err)
	}
	if err := ValidateAnalysisContract(canceled, file); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled validation=%v", err)
	}
}

// TestValidationAndUpdateNeverCreateOrRewriteInvalidIndexes checks the readonly admission boundary.
func TestValidationAndUpdateNeverCreateOrRewriteInvalidIndexes(t *testing.T) {
	root := t.TempDir()
	request := DefaultRequest(root)
	request.OutputPath = filepath.Join(root, "missing.sqlite")
	if err := ValidateAnalysisContract(t.Context(), request.OutputPath); err == nil {
		t.Fatal("missing index passed validation")
	}
	if _, err := Update(t.Context(), request); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing update=%v", err)
	}
	if _, err := os.Stat(request.OutputPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("validation created an index: %v", err)
	}
	data := []byte("invalid sqlite contents")
	if err := os.WriteFile(request.OutputPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(t.Context(), request); err == nil {
		t.Fatal("invalid index passed incremental admission")
	}
	after, err := os.ReadFile(request.OutputPath)
	if err != nil || string(after) != string(data) {
		t.Fatalf("invalid index changed: contents=%q error=%v", after, err)
	}
}

// TestSQLitePreparationLifecycle checks real generation, validation and persisted incremental source changes.
// This small native lifecycle contract remains enabled in short mode.
func TestSQLitePreparationLifecycle(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"main.go", "go.mod"} {
		fixturePath, err := testfixture.Path(filepath.ToSlash(filepath.Join("others", "flow-closure", name)))
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(fixturePath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	request := DefaultRequest(root)
	request.IndexConfig.MaxWorkers = 1
	request.IndexConfig.CrashIsolation = false
	request.IndexConfig.EnableLSP, request.IndexConfig.EnableSCIP = false, false
	request.IndexConfig.EnableSemanticPhase, request.IndexConfig.EnableGoAnalysis = false, false
	result, err := Generate(t.Context(), request)
	if err != nil || result.Path != filepath.Join(root, DefaultFileName) || result.Index == nil || len(result.Index.FailedFiles) != 0 {
		t.Fatalf("generate=%+v index=%+v error=%v", result, result.Index, err)
	}
	if err := ValidateAnalysisContract(t.Context(), result.Path); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAnalysisContractWithCapabilities(t.Context(), result.Path, request.IndexConfig.EnableStdlibCallableFallback, false); err != nil {
		t.Fatalf("disabled full-value-flow capability validation: %v", err)
	}
	if err := ValidateAnalysisContractWithCapabilities(t.Context(), result.Path, request.IndexConfig.EnableStdlibCallableFallback, true); err == nil {
		t.Fatal("disabled index passed validation for an enabled full-value-flow request")
	}
	if status, err := ReadFullValueFlowStatus(t.Context(), result.Path); err != nil || status != analysiscontract.FullValueFlowStatusDisabled {
		t.Fatalf("disabled full-value-flow status=%q error=%v", status, err)
	}
	capabilities, err := ReadDataflowCapabilities(t.Context(), result.Path)
	if err != nil || !capabilities.BaseValueFlowEnabled || capabilities.FullValueFlowEnabled {
		t.Fatalf("basic dataflow capabilities=%+v error=%v", capabilities, err)
	}
	if err := ValidateAnalysisContractWithDataflowCapabilities(t.Context(), result.Path, request.IndexConfig.EnableStdlibCallableFallback, true, false); err != nil {
		t.Fatalf("basic dataflow capability validation: %v", err)
	}
	before := preparationSourceLine(t, result.Path)
	path := filepath.Join(root, "main.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("// Shifted source coordinates.\n"), data...), 0o600); err != nil {
		t.Fatal(err)
	}
	updated, err := Update(t.Context(), request)
	if err != nil || updated.Path != result.Path || updated.Index == nil || len(updated.Index.FailedFiles) != 0 {
		t.Fatalf("update=%+v error=%v", updated, err)
	}
	if after := preparationSourceLine(t, result.Path); after != before+1 {
		t.Fatalf("incremental source line=%d, want %d", after, before+1)
	}
	if err := ValidateAnalysisContract(t.Context(), result.Path); err != nil {
		t.Fatal(err)
	}

	fullRequest := request
	fullRequest.OutputPath = filepath.Join(root, "full-value-flow.sqlite")
	fullRequest.IndexConfig.ParserOptions = indexer.FullValueFlowBuildOptions()
	full, err := Generate(t.Context(), fullRequest)
	if err != nil {
		t.Fatalf("build full-value-flow index: %v", err)
	}
	if err := ValidateAnalysisContractWithCapabilities(t.Context(), full.Path, fullRequest.IndexConfig.EnableStdlibCallableFallback, true); err != nil {
		t.Fatalf("enabled full-value-flow capability validation: %v", err)
	}
	if err := ValidateAnalysisContractWithCapabilities(t.Context(), full.Path, fullRequest.IndexConfig.EnableStdlibCallableFallback, false); err == nil {
		t.Fatal("enabled index passed validation for a disabled full-value-flow request")
	}
	if status, err := ReadFullValueFlowStatus(t.Context(), full.Path); err != nil || status != analysiscontract.FullValueFlowStatusComplete && status != analysiscontract.FullValueFlowStatusPartial {
		t.Fatalf("enabled full-value-flow status=%q error=%v", status, err)
	}
	fullCapabilities, err := ReadDataflowCapabilities(t.Context(), full.Path)
	if err != nil || !fullCapabilities.BaseValueFlowEnabled || !fullCapabilities.FullValueFlowEnabled {
		t.Fatalf("full dataflow capabilities=%+v error=%v", fullCapabilities, err)
	}

	offRequest := request
	offRequest.OutputPath = filepath.Join(root, "off-dataflow.sqlite")
	offRequest.IndexConfig.DisableValueFlow = true
	off, err := Generate(t.Context(), offRequest)
	if err != nil {
		t.Fatalf("build dataflow-off index: %v", err)
	}
	offCapabilities, err := ReadDataflowCapabilities(t.Context(), off.Path)
	if err != nil || offCapabilities.BaseValueFlowEnabled || offCapabilities.FullValueFlowEnabled || offCapabilities.FullValueFlowStatus != analysiscontract.FullValueFlowStatusDisabled {
		t.Fatalf("off dataflow capabilities=%+v error=%v", offCapabilities, err)
	}
	if err := ValidateAnalysisContractWithDataflowCapabilities(t.Context(), off.Path, offRequest.IndexConfig.EnableStdlibCallableFallback, false, false); err != nil {
		t.Fatalf("off dataflow capability validation: %v", err)
	}
	if err := ValidateAnalysisContractWithDataflowCapabilities(t.Context(), off.Path, offRequest.IndexConfig.EnableStdlibCallableFallback, true, false); err == nil {
		t.Fatal("off dataflow index passed validation for a basic dataflow request")
	}
}

// preparationSourceLine observes persisted source facts after reopening the store.
func preparationSourceLine(t *testing.T, path string) int {
	t.Helper()
	store, err := graph_sqlite.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	}()
	nodes, err := store.QueryNodesContext(t.Context(), graph_store.NodeQuery{Text: "Source", Kinds: []string{string(basetypes.KindFunction)}, FilePaths: []string{"main.go"}})
	if err != nil || len(nodes) != 1 || nodes[0].Name != "Source" {
		t.Fatalf("source query=%+v error=%v", nodes, err)
	}
	return nodes[0].StartLine
}
