package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/extractor"

	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

type snippetExtractor struct {
	calls []string
}

// TestExtractFindingSnippetsActualRange covers the production filesystem extraction boundary.
func TestExtractFindingSnippetsActualRange(t *testing.T) {
	root := t.TempDir()
	const source = "first\n\nthird\nfourth\nfifth\nsixth\n"
	if err := os.WriteFile(filepath.Join(root, "source.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	config := NewEngineConfig()
	config.ContextLines = 2
	config.Extractor = extractor.NewFileExtractor(root, extractor.ExtractOptions{MaxLines: 4})
	engine := &Engine{config: config}
	f := &types.Finding{Subject: &toolscontract.NodeInfo{FilePath: "source.go", StartLine: 3, EndLine: 3}}
	if errs := engine.extractFindingSnippets(f); len(errs) != 0 {
		t.Fatal(errs)
	}
	want := types.SourceSnippet{FilePath: "source.go", StartLine: 1, EndLine: 4, Content: "first\n\nthird\nfourth"}
	if len(f.SourceSnippets) != 1 || f.SourceSnippets[0] != want {
		t.Fatalf("snippets = %+v, want %+v", f.SourceSnippets, want)
	}
	if f.Subject.StartLine != 3 || f.Subject.EndLine != 3 {
		t.Fatal("source quotation changed the finding anchor")
	}
	if errs := engine.extractFindingSnippets(f); len(errs) != 0 {
		t.Fatal(errs)
	}
	if len(f.SourceSnippets) != 1 {
		t.Fatalf("repeated extraction duplicated the quotation: %+v", f.SourceSnippets)
	}
}

func (e *snippetExtractor) ExtractFunction(string, int, int) (string, error) {
	return "", nil
}

func (e *snippetExtractor) ExtractContext(filePath string, startLine, endLine, _ int) (extractor.SourceExcerpt, error) {
	key := fmt.Sprintf("%s:%d:%d", filePath, startLine, endLine)
	e.calls = append(e.calls, key)
	return extractor.SourceExcerpt{StartLine: startLine, EndLine: endLine, Content: key}, nil
}

// TestExtractFindingSnippets verifies exact-range deduplication within one finding.
func TestExtractFindingSnippets(t *testing.T) {
	tests := []struct {
		name         string
		finding      *types.Finding
		wantSnippets int
		wantCalls    int
	}{
		{
			name: "preserves distinct ranges in same file",
			finding: &types.Finding{
				Subject: &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 10, EndLine: 12},
				Target:  &toolscontract.NodeInfo{FilePath: "main.go", StartLine: 40, EndLine: 42},
			},
			wantSnippets: 2,
			wantCalls:    2,
		},
		{
			name: "does not append an existing exact range",
			finding: &types.Finding{
				SourceSnippets: []types.SourceSnippet{{
					FilePath: "src/main.go", StartLine: 10, EndLine: 12, Content: "existing",
				}},
				Subject: &toolscontract.NodeInfo{FilePath: `src\main.go`, StartLine: 10, EndLine: 12},
			},
			wantSnippets: 1,
			wantCalls:    0,
		},
		{
			name:         "accepts nil finding",
			finding:      nil,
			wantSnippets: 0,
			wantCalls:    0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ext := &snippetExtractor{}
			config := NewEngineConfig()
			config.Extractor = ext
			engine := &Engine{config: config}
			engine.extractFindingSnippets(tt.finding)
			if len(ext.calls) != tt.wantCalls {
				t.Fatalf("ExtractContext calls = %d, want %d", len(ext.calls), tt.wantCalls)
			}
			if tt.finding != nil && len(tt.finding.SourceSnippets) != tt.wantSnippets {
				t.Fatalf("SourceSnippets = %d, want %d", len(tt.finding.SourceSnippets), tt.wantSnippets)
			}
		})
	}
}

// TestPathFingerprintUsesNodeLocations verifies that edge metadata does not split logical paths.
func TestPathFingerprintUsesTraversalDirectionNotVia(t *testing.T) {
	from := &toolscontract.NodeInfo{ID: "from", FilePath: "main.go", StartLine: 10}
	to := &toolscontract.NodeInfo{ID: "to", FilePath: "main.go", StartLine: 20}
	base := &toolscontract.EdgeInfo{From: from.ID, To: to.ID, Kind: "calls", Origin: "ast", Line: 11, Vias: []string{"grpc.stub"}}
	differentVia := *base
	differentVia.Vias = []string{"sql.callsite"}
	differentRelation := *base
	differentRelation.Kind = "spawns"
	reversed := *base
	reversed.TraversalDirection = toolscontract.FlowDirectionReverse

	baseFingerprint := pathFingerprint([]types.PathHop{{From: from, Edge: base, To: to}})
	if got := pathFingerprint([]types.PathHop{{From: from, Edge: &differentVia, To: to}}); got != baseFingerprint {
		t.Fatalf("Vias changed path fingerprint: got %q, want %q", got, baseFingerprint)
	}
	if got := pathFingerprint([]types.PathHop{{From: from, Edge: &differentRelation, To: to}}); got != baseFingerprint {
		t.Fatalf("edge relation changed path fingerprint: got %q, want %q", got, baseFingerprint)
	}
	if got := pathFingerprint([]types.PathHop{{From: from, Edge: &reversed, To: to}}); got != baseFingerprint {
		t.Fatalf("traversal metadata changed path fingerprint: got %q, want %q", got, baseFingerprint)
	}
}
