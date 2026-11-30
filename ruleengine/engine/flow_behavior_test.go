package engine

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

// behaviorEngine supplies actual native traversal instead of accepting canned provider paths.
func behaviorEngine(t *testing.T, current rule.Rule, connected bool) *Engine {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("Source\nOther\nBridge\nSink\n"), 0o600))
	graph := graph_memory.New()
	ids := make(map[string]string)
	var nodes []*basetypes.Node
	for index, name := range []string{"Source", "Other", "Bridge", "Sink"} {
		target := basetypes.ToNode{IsResolved: true, Name: name, QualName: "app." + name, FilePath: "main.go", StartLine: index + 1, Language: basetypes.LanguageGo}
		ids[name] = target.ToNodeID()
		kind := basetypes.KindFunction
		if current.GetMode() == rule.ModeTF {
			kind = basetypes.KindVariable
		}
		nodes = append(nodes, &basetypes.Node{ID: target.ToNodeID(), Name: name, QualName: target.QualName, FilePath: target.FilePath,
			StartLine: target.StartLine, EndLine: target.StartLine, Language: target.Language, Kind: kind})
	}
	kind := basetypes.EdgeCalls
	if current.GetMode() == rule.ModeTF {
		kind = basetypes.EdgeValueFlow
	}
	var edges []*basetypes.Edge
	if connected {
		for _, pair := range [][2]string{{"Source", "Bridge"}, {"Other", "Bridge"}, {"Bridge", "Sink"}} {
			edges = append(edges, &basetypes.Edge{From: ids[pair[0]], To: ids[pair[1]], Kind: kind, Origin: basetypes.OriginASTResolved})
		}
	}
	require.NoError(t, graph.AddBatchContext(t.Context(), nodes, edges))
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: graph})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	config := NewEngineConfig()
	config.SourceRoot = root
	return New(Resources{Session: owner}, &rule.RuleSet{Rules: []rule.Rule{current}}, config)
}

// TestNativeEngineFlowBehavior retains legacy scan intentions through real CF and TF queries.
func TestNativeEngineFlowBehavior(t *testing.T) {
	for _, mode := range []rule.RuleMode{rule.ModeCF, rule.ModeTF} {
		t.Run(string(mode), func(t *testing.T) {
			for _, scenario := range []string{"paired", "source only", "sink only", "partial source", "missing sources", "missing sink", "disconnected", "multiple sources", "sanitized", "different sanitizer", "language match", "language mismatch", "gadget", "unmatched gadget"} {
				t.Run(scenario, func(t *testing.T) {
					current := rule.Rule{Name: "flow", Description: "native behavioral regression", Mode: mode, Locate: rule.LocateNode,
						Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection, ConfirmationKind: evidencekind.Data,
						Sources: []string{"Source"}, Sinks: []string{"Sink"}}
					want := []string{"Source->Bridge->Sink"}
					connected := true
					var gadgets []string
					switch scenario {
					case "source only":
						current.Sinks = nil
					case "sink only":
						current.Sources, want = nil, []string{"Other->Bridge->Sink", "Source->Bridge->Sink"}
					case "partial source":
						current.Sources = []string{"Missing", "Source"}
					case "missing sources":
						current.Sources, want = []string{"Missing"}, nil
					case "missing sink":
						current.Sinks, want = []string{"Missing"}, nil
					case "disconnected":
						connected, want = false, nil
					case "multiple sources":
						current.Sources, want = []string{"Source", "Other"}, []string{"Other->Bridge->Sink", "Source->Bridge->Sink"}
					case "sanitized":
						current.Sanitizers, want = []string{"Bridge"}, nil
					case "different sanitizer":
						current.Sanitizers = []string{"Missing"}
					case "language match":
						current.Languages = []string{basetypes.LanguageGo}
					case "language mismatch":
						current.Languages, want = []string{basetypes.LanguagePython}, nil
					case "gadget":
						current.Gadgets, gadgets = []string{"Bridge"}, []string{"Bridge"}
					case "unmatched gadget":
						current.Gadgets = []string{"Missing"}
					}
					scanner := behaviorEngine(t, current, connected)
					findings, err := scanner.RunWithContext(t.Context())
					require.NoError(t, err)
					var actual []string
					for _, finding := range findings {
						var names []string
						for index, hop := range finding.Path {
							require.NotNil(t, hop.From)
							require.NotNil(t, hop.To)
							if index == 0 {
								names = append(names, hop.From.Name)
							}
							names = append(names, hop.To.Name)
						}
						actual = append(actual, strings.Join(names, "->"))
						require.Equal(t, mode, finding.RuleType)
						require.Equal(t, gadgets, finding.Gadgets)
					}
					sort.Strings(actual)
					require.Equal(t, want, actual)
				})
			}
		})
	}
}
