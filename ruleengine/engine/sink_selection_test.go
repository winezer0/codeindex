package engine

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeSinkSelection preserves enumeration, executable defaults, overrides and regex matching.
func TestNativeSinkSelection(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		selector string
		filters  *rule.EndpointFilters
		want     []string
	}{
		{name: "executable defaults", selector: "exec", want: []string{"Runtime.exec", "exec"}},
		{name: "explicit file", selector: "exec", filters: &rule.EndpointFilters{Kinds: []string{string(basetypes.KindFile)}}, want: []string{"cmd_exec/File.java"}},
		{name: "regex", selector: `^Runtime\.exec$`, want: []string{"Runtime.exec"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			graph := graph_memory.New()
			var nodes []*basetypes.Node
			for index, item := range []struct {
				name, qualified string
				kind            basetypes.NodeKind
			}{
				{"Runtime.exec", "Runtime.exec", basetypes.KindMethod},
				{"exec", "app.Local.exec", basetypes.KindMethod},
				{"cmd_exec/File.java", "app.cmd_exec.File", basetypes.KindFile},
				{"cmd", "app.cmd_exec.cmd", basetypes.KindParam},
				{"cmd_exec.Type", "app.cmd_exec.Type", basetypes.KindType},
			} {
				target := basetypes.ToNode{IsResolved: true, Name: item.name, QualName: item.qualified, FilePath: "test.java", StartLine: index + 1, Language: basetypes.LanguageJava}
				nodes = append(nodes, &basetypes.Node{ID: target.ToNodeID(), Name: item.name, QualName: item.qualified, Kind: item.kind,
					FilePath: target.FilePath, StartLine: target.StartLine, EndLine: target.StartLine, Language: target.Language})
			}
			require.NoError(t, graph.AddBatchContext(t.Context(), nodes, nil))
			root := t.TempDir()
			owner, err := queryserv.NewSession(queryserv.SessionConfig{Source: graph, Root: root})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, owner.Close()) })
			current := rule.Rule{Name: "sink selection", Description: "native sink enumeration", Locate: rule.LocateNode, Mode: rule.ModeCF,
				Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection, ConfirmationKind: evidencekind.Data,
				Languages: []string{basetypes.LanguageJava}, Sinks: []string{scenario.selector}, SinkFilters: scenario.filters}
			config := NewEngineConfig()
			config.SourceRoot = root
			findings, err := New(Resources{Session: owner}, &rule.RuleSet{Rules: []rule.Rule{current}}, config).RunWithContext(t.Context())
			require.NoError(t, err)
			var actual []string
			for _, finding := range findings {
				require.NotNil(t, finding.Subject)
				actual = append(actual, finding.Subject.Name)
			}
			sort.Strings(actual)
			require.Equal(t, scenario.want, actual)
		})
	}
}
