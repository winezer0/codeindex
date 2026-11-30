package ruleengine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// validRule builds the same validated contract expected from caller-owned YAML corpora.
func validRule(locate rule.LocateKind, mode rule.RuleMode) *rule.Rule {
	return &rule.Rule{Name: "test", Description: "portable scanning test", Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection, ConfirmationKind: evidencekind.Call, Locate: locate, Mode: mode, Sinks: []string{"Sink"}}
}

// scanSession supplies a real native graph, query owner and isolated text source.
func scanSession(t *testing.T) (*queryserv.Session, string) {
	owner, root, _ := scanSessionGraph(t, true)
	return owner, root
}

// scanSessionGraph exposes the real native graph for bounded publication regression tests.
func scanSessionGraph(t *testing.T, connected bool) (*queryserv.Session, string, *graph_memory.Graph) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("Source\nSink\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	graph := graph_memory.New()
	sinkTarget := basetypes.ToNode{IsResolved: true, Name: "Sink", QualName: "app.Sink", FilePath: "main.go", StartLine: 2, Language: basetypes.LanguageGo}
	nodes := []*basetypes.Node{
		{ID: "source", Name: "Source", QualName: "app.Source", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, FilePath: "main.go", StartLine: 1, EndLine: 1},
		{ID: sinkTarget.ToNodeID(), Name: "Sink", QualName: "app.Sink", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, FilePath: "main.go", StartLine: 2, EndLine: 2},
	}
	var edges []*basetypes.Edge
	if connected {
		edges = []*basetypes.Edge{{From: "source", To: sinkTarget.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}
	}
	if err := graph.AddBatchContext(t.Context(), nodes, edges); err != nil {
		t.Fatal(err)
	}
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: graph})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	return owner, root, graph
}

// TestScan shares one text scan and one snapshot across direct, NODE and CODE flow rules.
func TestScan(t *testing.T) {
	owner, root := scanSession(t)
	node := validRule(rule.LocateNode, rule.ModeCF)
	node.Sources = []string{"Source"}
	code := validRule(rule.LocateCode, rule.ModeCF)
	code.Sources = []string{"Source"}
	result := Scan(t.Context(), Request{Session: owner, Code: codematch.Request{Root: root, Rules: []*rule.Rule{validRule(rule.LocateCode, rule.ModeNone), node, code}}, Options: toolscontract.FlowQueryOptions{MaxDepth: 5, Limit: 10}})
	for index, item := range result.Rules {
		if item.Error != nil || item.Incomplete {
			t.Fatalf("rule %d=%+v", index, item)
		}
	}
	if result.TextDiagnostics.ScannedFiles != 1 || len(result.Rules[0].Text) != 1 || result.Rules[0].Text[0].Text.MatchedText != "Sink" || result.Rules[0].ScannedFiles != 1 {
		t.Fatalf("text scan=%+v", result)
	}
	native, anchored := result.Rules[1].Node, result.Rules[2].Code
	if native == nil || anchored == nil {
		t.Fatal("native graph execution result missing")
	}
	if len(native.Candidates.Items) != 1 {
		t.Fatalf("NODE candidates=%d paths=%d gaps=%v", len(native.Candidates.Items), len(native.Pair.Paths), native.Pair.Gaps)
	}
	if len(anchored.Flows) != 1 || len(anchored.Flows[0].Candidates.Items) != 1 || native.Prepared.SnapshotIdentity != anchored.Prepared.SnapshotIdentity {
		t.Fatalf("CODE sources=%d sinks=%d flows=%d snapshot_equal=%v", len(anchored.Prepared.Sources), len(anchored.Prepared.Sinks), len(anchored.Flows), native.Prepared.SnapshotIdentity == anchored.Prepared.SnapshotIdentity)
	}
	if anchored.Prepared.Sources[0].MatchIndex != 0 || anchored.Prepared.Sinks[0].MatchIndex != 1 || native.Candidates.Items[0].Path.Edges[0].Kind != basetypes.EdgeCalls {
		t.Fatalf("occurrence identity or edge lost: %+v", anchored)
	}
	// Scanning borrows the caller's owner; it must remain usable after return.
	if err := owner.WithService(t.Context(), func(*queryserv.Service) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

// TestScanFailures preserves independent text results and reports unavailable graph work explicitly.
func TestScanFailures(t *testing.T) {
	for _, name := range []string{"nil_context", "canceled", "invalid_rule", "missing_session", "closed_session", "empty", "text_error"} {
		t.Run(name, func(t *testing.T) {
			owner, root := scanSession(t)
			current := validRule(rule.LocateNode, rule.ModeCF)
			request := Request{Session: owner, Code: codematch.Request{Root: root, Rules: []*rule.Rule{current}}, Options: toolscontract.FlowQueryOptions{MaxDepth: 5}}
			ctx := t.Context()
			switch name {
			case "nil_context":
				ctx = nil
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "invalid_rule":
				request.Code.Rules = []*rule.Rule{nil, {}, validRule(rule.LocateCode, rule.ModeNone)}
			case "missing_session":
				request.Session = nil
			case "closed_session":
				if err := owner.Close(); err != nil {
					t.Fatal(err)
				}
			case "empty":
				request.Code.Rules = nil
			case "text_error":
				request.Code.Root = filepath.Join(root, "absent")
				request.Code.Rules = []*rule.Rule{validRule(rule.LocateCode, rule.ModeCF)}
			}
			result := Scan(ctx, request)
			if name == "empty" {
				if len(result.Rules) != 0 {
					t.Fatalf("empty=%+v", result)
				}
				return
			}
			if result.Rules[0].Error == nil || !result.Rules[0].Incomplete {
				t.Fatalf("failure suppressed: %+v", result)
			}
			if name == "invalid_rule" && (result.Rules[1].Error == nil || result.Rules[2].Error != nil || len(result.Rules[2].Text) != 1) {
				t.Fatalf("independent rule lost: %+v", result)
			}
			if name == "canceled" && !errors.Is(result.Rules[0].Error, context.Canceled) {
				t.Fatalf("cancellation lost: %v", result.Rules[0].Error)
			}
		})
	}
}
