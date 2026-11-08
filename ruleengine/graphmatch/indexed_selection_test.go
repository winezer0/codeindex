package graphmatch

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexedSinkOnlySelection checks declared API names against real C-family persisted facts.
func TestIndexedSinkOnlySelection(t *testing.T) {
	for _, test := range []struct{ language, selector string }{{basetypes.LanguageC, "execve"}, {basetypes.LanguageCpp, "popen"}} {
		t.Run(test.language, func(t *testing.T) {
			root, err := filepath.Abs(filepath.Join("..", "..", "..", "vulndemo", "others", "rule-endpoint-selection", test.language))
			if err != nil {
				t.Fatal(err)
			}
			base := graph_memory.New()
			config := indexer.DefaultConfig()
			config.MaxWorkers, config.CrashIsolation = 1, false
			config.EnableLSP, config.EnableGoAnalysis, config.EnableSCIP, config.EnableTSTypes, config.EnableSemanticPhase = false, false, false, false, false
			config.DisableValueFlow, config.RouteMapMode = true, "off"
			index, err := indexer.New(base, indexer.NewRegistry(), config, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := index.IndexCtx(t.Context(), root); err != nil {
				_ = index.Close()
				t.Fatal(err)
			}
			if err := index.Close(); err != nil {
				t.Fatal(err)
			}
			owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: base})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := owner.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := owner.WithService(t.Context(), func(service *queryserv.Service) error {
				resolution, err := service.ResolveSymbolCandidates(t.Context(), toolscontract.ResolveSymbolCandidatesRequest{Query: test.selector, Scope: toolscontract.ScopeFilter{Language: test.language}})
				if err != nil {
					return err
				}
				t.Logf("resolution=%s candidates=%d", resolution.ResolutionState, len(resolution.Candidates))
				for _, candidate := range resolution.Candidates {
					t.Logf("candidate name=%s qualified=%s kind=%s language=%s exact=%v qualified_identity=%v constrained=%v reason=%s", candidate.Node.Name, candidate.Node.QualName, candidate.Node.Kind, candidate.Node.Language, candidate.ExactMatch, candidate.QualifiedIdentity, candidate.IdentityConstrained, candidate.MatchReason)
				}
				catalog, err := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{Text: test.selector, Languages: []string{test.language}, CatalogPage: toolscontract.CatalogPage{Limit: 100}})
				if err != nil {
					return err
				}
				for _, node := range catalog.Nodes {
					t.Logf("catalog name=%s qualified=%s kind=%s language=%s", node.Name, node.QualName, node.Kind, node.Language)
				}
				prepared, err := Prepare(t.Context(), service, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sinks: []string{test.selector}, Languages: []string{test.language}}})
				if err != nil {
					return err
				}
				if len(prepared.Sinks) == 0 || prepared.Sinks[0].Node == nil || prepared.Sinks[0].Node.Name != test.selector {
					t.Fatalf("declared sink missing; IDs=%v incomplete=%v", endpointIDs(prepared.Sinks), prepared.Incomplete)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
