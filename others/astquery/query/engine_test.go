package query

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

func TestIsTestPathUsesSharedExclusionPolicy(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{path: "src/service_test.go", want: true},
		{path: "src/__mocks__/client.ts", want: true},
		{path: "src/service.go", want: false},
	}
	for _, test := range tests {
		if got := IsTestPath(test.path); got != test.want {
			t.Fatalf("IsTestPath(%q) = %v, want %v", test.path, got, test.want)
		}
	}
}

func TestRunOnSourceWithRawPattern(t *testing.T) {
	result, err := RunOnSource(context.Background(), Options{
		Pattern: `(function_declaration name: (identifier) @match)`,
	}, "demo.go", "go", []byte("package demo\nfunc Handle() {}\n"))
	if err != nil {
		t.Fatalf("run query: %v", err)
	}
	if result.Total != 1 || result.Matches[0].Text != "Handle" {
		t.Fatalf("unexpected query result: %#v", result)
	}
}

func TestRunRejectsDetectorMissingFromInjectedRegistry(t *testing.T) {
	_, err := RunOnSource(context.Background(), Options{
		Detector: "missing",
		Registry: detector.NewRegistry(),
	}, "demo.go", "go", []byte("package demo"))
	if err == nil {
		t.Fatal("missing detector unexpectedly succeeded")
	}
}
