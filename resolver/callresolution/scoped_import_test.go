package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveScopedImport verifies unit precedence and ambiguity fallback.
func TestResolveScopedImport(t *testing.T) {
	t.Parallel()
	a := &basetypes.Node{ID: "a"}
	b := &basetypes.Node{ID: "b"}
	tests := []struct {
		name string
		req  ScopedImportRequest
		want string
	}{
		{name: "unit", req: ScopedImportRequest{UnitCandidates: []*basetypes.Node{a}, FileCandidates: []*basetypes.Node{b}}, want: "a"},
		{name: "ambiguous unit uses file", req: ScopedImportRequest{UnitCandidates: []*basetypes.Node{a, b}, FileCandidates: []*basetypes.Node{a}}, want: "a"},
		{name: "file", req: ScopedImportRequest{FileCandidates: []*basetypes.Node{nil, b}}, want: "b"},
		{name: "ambiguous file", req: ScopedImportRequest{FileCandidates: []*basetypes.Node{a, b}}},
		{name: "empty"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveScopedImport(test.req)
			if got == nil && test.want == "" {
				return
			}
			if got == nil || got.ID != test.want {
				t.Fatalf("ResolveScopedImport() = %#v, want %q", got, test.want)
			}
		})
	}
}

// TestResolveImportedFiles verifies cross-binding agreement.
func TestResolveImportedFiles(t *testing.T) {
	t.Parallel()
	a := &basetypes.Node{ID: "a"}
	b := &basetypes.Node{ID: "b"}
	tests := []struct {
		name  string
		files [][]*basetypes.Node
		want  string
	}{
		{name: "shared", files: [][]*basetypes.Node{{a}, {a}}, want: "a"},
		{name: "conflict", files: [][]*basetypes.Node{{a}, {b}}},
		{name: "ambiguous file skipped", files: [][]*basetypes.Node{{a, b}, {a}}, want: "a"},
		{name: "empty"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveImportedFiles(test.files)
			if got == nil && test.want == "" {
				return
			}
			if got == nil || got.ID != test.want {
				t.Fatalf("ResolveImportedFiles() = %#v, want %q", got, test.want)
			}
		})
	}
}
