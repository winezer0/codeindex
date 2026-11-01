package queryserv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestSourceOperationsConfinesAndBoundsSyntax exercises syntax availability independently of graph flow.
func TestSourceOperationsConfinesAndBoundsSyntax(t *testing.T) {
	for _, test := range []struct {
		name, file, source, gap string
		wantError               bool
	}{
		{"valid", "sample.go", "package p\nfunc f(){ value := format(\n request(),\n )\n sink(value) }\n", "", false},
		{"parse error", "sample.go", "package p\nfunc {", "", true},
		{"unsupported", "sample.unknown", "x = y", "syntax_language_unavailable", false},
		{"source budget", "sample.go", strings.Repeat("\n", 4001), "syntax_source_budget_exhausted", false},
		{"operation budget", "sample.go", "package p\nfunc f(){\n value := format(\n" + strings.Repeat("request(),\n", 34) + ")\n sink(value)\n}\n", toolscontract.GapSyntaxOperationBudget, false},
		{"denied", "../outside.go", "package p", "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if !strings.HasPrefix(test.file, "..") {
				if err := os.WriteFile(filepath.Join(root, test.file), []byte(test.source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			service, err := NewServiceWithRoot(graph_memory.New(), root)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			result, err := service.SourceOperations(t.Context(), toolscontract.SourceOperationsRequest{FilePath: test.file, AllowedPaths: []string{test.file}})
			if (err != nil) != test.wantError {
				t.Fatalf("error=%v", err)
			}
			if test.gap != "" && !reflect.DeepEqual(result.Gaps, []string{test.gap}) {
				t.Fatalf("gaps=%v", result.Gaps)
			}
			if test.name == "valid" {
				found := false
				for _, operation := range result.Operations {
					if operation.Text == "value := format(\n request(),\n )" && operation.StartLine == 2 && operation.EndLine == 4 {
						found = true
					}
				}
				if !found {
					t.Fatalf("multiline assignment missing: %#v", result)
				}
			}
		})
	}
}

// TestSourceOperationsLifecycle reuses parser resources and closes them independently of the graph reader.
func TestSourceOperationsLifecycle(t *testing.T) {
	const file = "sample.go"
	const source = "package p\nfunc f(){ sink(input()) }\n"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	service, err := NewServiceWithRoot(graph_memory.New(), root)
	if err != nil {
		t.Fatal(err)
	}
	request := toolscontract.SourceOperationsRequest{FilePath: file, AllowedPaths: []string{file}}
	if _, err := service.SourceOperations(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	registry := service.syntaxRuntime.syntaxRegistry
	if registry == nil {
		t.Fatal(sourceOperationServiceClosed)
	}
	if _, err := service.SourceOperations(t.Context(), request); err != nil || service.syntaxRuntime.syntaxRegistry != registry {
		t.Fatalf("registry reuse error=%v", err)
	}
	borrowed, err := NewServiceWithSyntaxRuntime(graph_memory.New(), root, service.syntaxRuntime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := borrowed.SourceOperations(t.Context(), request); err != nil || borrowed.syntaxRuntime.syntaxRegistry != registry {
		t.Fatalf("shared runtime error=%v", err)
	}
	if err := borrowed.CloseSourceOperations(); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SourceOperations(t.Context(), request); err != nil {
		t.Fatalf("borrower closed owner's runtime: %v", err)
	}
	if err := service.CloseSourceOperations(); err != nil {
		t.Fatal(err)
	}
	if err := service.CloseSourceOperations(); err != nil {
		t.Fatal(err)
	}
	if service.syntaxRuntime.syntaxRegistry != nil {
		t.Fatal(sourceOperationRegistryCloseError)
	}
	if _, err := service.SourceOperations(t.Context(), request); err == nil || err.Error() != sourceOperationServiceClosed {
		t.Fatalf("closed query=%v", err)
	}
	if _, err := borrowed.SourceOperations(t.Context(), request); err == nil || err.Error() != sourceOperationServiceClosed {
		t.Fatalf("borrowed runtime query=%v", err)
	}
}

// TestSourceOperationsCancellation leaves a cancelled query empty and the shared runtime reusable.
func TestSourceOperationsCancellation(t *testing.T) {
	service, err := NewServiceWithRoot(graph_memory.New(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	result, err := service.SourceOperations(ctx, toolscontract.SourceOperationsRequest{FilePath: "missing.go"})
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(result, toolscontract.SourceOperationsResult{}) {
		t.Fatalf("cancelled result=%#v error=%v", result, err)
	}
	if service.syntaxRuntime.syntaxRegistry != nil {
		t.Fatal("cancelled query initialized parser resources")
	}
	if _, err := NewServiceWithSyntaxRuntime(graph_memory.New(), "", nil); err == nil || err.Error() != sourceOperationRuntimeRequired {
		t.Fatalf("missing borrowed runtime error=%v", err)
	}
	if _, err := NewServiceWithSyntaxRuntime(nil, "", NewSourceOperationRuntime()); !errors.Is(err, toolscontract.ErrNilStore) {
		t.Fatalf("missing graph reader error=%v", err)
	}
	if _, err := NewServiceWithSyntaxRuntime(graph_memory.New(), filepath.Join(t.TempDir(), "missing"), NewSourceOperationRuntime()); err == nil {
		t.Fatal("invalid source root accepted")
	}
}

// TestSourceOperationsRangeRetainsFileContext verifies late functions without parsing fabricated fragments.
func TestSourceOperationsRangeRetainsFileContext(t *testing.T) {
	const file = "large.go"
	source := "package p\r\n" + strings.Repeat("\r\n", 4001) + "func tail(){\r\n sink(input())\r\n}\r\n"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	service, err := NewServiceWithRoot(graph_memory.New(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	request := toolscontract.SourceOperationsRequest{FilePath: file, AllowedPaths: []string{file}}
	bounded, err := service.SourceOperations(t.Context(), request)
	if err != nil || !reflect.DeepEqual(bounded.Gaps, []string{toolscontract.GapSyntaxSourceBudgetExhausted}) {
		t.Fatalf("whole file result=%#v error=%v", bounded, err)
	}
	request.StartLine, request.EndLine = 4003, 4005
	result, err := service.SourceOperations(t.Context(), request)
	if err != nil || len(result.Gaps) != 0 {
		t.Fatalf("range gaps=%v error=%v", result.Gaps, err)
	}
	var texts []string
	for _, operation := range result.Operations {
		texts = append(texts, operation.Text)
	}
	if !reflect.DeepEqual(texts, []string{"sink(input())", "input()"}) {
		t.Fatalf("range operation texts=%q", texts)
	}
	operation := result.Operations[0]
	if operation.Text != "sink(input())" || operation.StartLine != 4004 || operation.Owner.StartLine != 4003 ||
		operation.StartByte != uint32(strings.Index(source, "sink(input())")) {
		t.Fatalf("source identity changed: %#v", operation)
	}
	for _, bounds := range [][2]int{{0, 4005}, {4005, 4003}, {4003, 5000}} {
		request.StartLine, request.EndLine = bounds[0], bounds[1]
		got, err := service.SourceOperations(t.Context(), request)
		want := toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxInvalidRange}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("bounds=%v result=%#v error=%v", bounds, got, err)
		}
	}
	// A scoped request cannot hide parse errors elsewhere in the same file.
	if err := os.WriteFile(filepath.Join(root, file), []byte(source+"func {"), 0600); err != nil {
		t.Fatal(err)
	}
	request.StartLine, request.EndLine = 4003, 4005
	if got, err := service.SourceOperations(t.Context(), request); err == nil || len(got.Operations) != 0 {
		t.Fatalf("invalid full-file syntax admitted range: %#v error=%v", got, err)
	}
}
