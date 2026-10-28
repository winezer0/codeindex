package queryserv

import (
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
	registry := service.syntaxRegistry
	if registry == nil {
		t.Fatal(sourceOperationServiceClosed)
	}
	if _, err := service.SourceOperations(t.Context(), request); err != nil || service.syntaxRegistry != registry {
		t.Fatalf("registry reuse error=%v", err)
	}
	borrowed, err := NewServiceWithRoot(graph_memory.New(), root)
	if err != nil {
		t.Fatal(err)
	}
	borrowed.SourceOperationRuntime = service.SourceOperationRuntime
	if _, err := borrowed.SourceOperations(t.Context(), request); err != nil || borrowed.syntaxRegistry != registry {
		t.Fatalf("shared runtime error=%v", err)
	}
	if err := service.CloseSourceOperations(); err != nil {
		t.Fatal(err)
	}
	if err := service.CloseSourceOperations(); err != nil {
		t.Fatal(err)
	}
	if service.syntaxRegistry != nil {
		t.Fatal(sourceOperationRegistryCloseError)
	}
	if _, err := service.SourceOperations(t.Context(), request); err == nil || err.Error() != sourceOperationServiceClosed {
		t.Fatalf("closed query=%v", err)
	}
	if _, err := borrowed.SourceOperations(t.Context(), request); err == nil || err.Error() != sourceOperationServiceClosed {
		t.Fatalf("borrowed runtime query=%v", err)
	}
}
