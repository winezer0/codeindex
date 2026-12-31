package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestImportedCatalogCandidatesRespectPackageIdentity preserves unknown calls without crossing an explicit standard-library boundary.
func TestImportedCatalogCandidatesRespectPackageIdentity(t *testing.T) {
	for _, test := range []struct {
		name, pkg, candidatePkg, symbol string
		want                            bool
	}{
		{"bytes reader rejects archive", "bytes", "archive/tar", "NewReader", false},
		{"bytes reader rejects gzip", "bytes", "compress/gzip", "NewReader", false},
		{"strings join rejects project function", "strings", "factpath", "Join", false},
		{"matching package remains candidate", "bytes", "bytes", "NewReader", true},
		{"unknown package remains candidate", "", "archive/tar", "Next", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
			candidate := &basetypes.Node{ID: "candidate", Kind: basetypes.KindFunction, Name: test.symbol, PkgName: test.candidatePkg, Language: basetypes.LanguageGo}
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: test.symbol, Language: basetypes.LanguageGo, PkgName: test.pkg}.InitToNodeID(), Meta: map[string]any{basetypes.MetaImportPath: test.pkg}}
			ctx := &ResolverContext{context: context.Background(), nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
			if !test.want {
				resolution.CandidateDecision([]resolution.Candidate{{Node: candidate}}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, basetypes.ResolverReasonImportedCallFallback).Apply(edge)
				if ids := resolution.ExistingCandidateIDs(edge); len(ids) != 1 || ids[0] != candidate.ID {
					t.Fatalf("initial weak candidate missing: %v", ids)
				}
			}
			annotateCandidateEvidence(ctx, edge, []*basetypes.Node{candidate}, basetypes.CandidateMatchNameOrPath, basetypes.ResolverReasonImportedCallFallback, test.pkg, test.symbol)
			ids := resolution.ExistingCandidateIDs(edge)
			if test.want {
				if len(ids) != 1 || ids[0] != candidate.ID || basetypes.IsResolvedTarget(edge.To) {
					t.Fatalf("candidate identity/state: %v, %s", ids, edge.To)
				}
			} else if len(ids) != 0 {
				t.Fatalf("conflicting package retained: %v", ids)
			}
			if !test.want {
				exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
				if err != nil || len(exclusions) != 1 || exclusions[0].CandidateID != candidate.ID || exclusions[0].Reason != basetypes.CandidateExclusionPackagePathConflict || exclusions[0].Evidence != basetypes.EvidenceExplicitImport {
					t.Fatalf("package exclusion lost: %#v, %v", exclusions, err)
				}
				annotateCandidateEvidence(ctx, edge, []*basetypes.Node{candidate}, basetypes.CandidateMatchNameOrPath, basetypes.ResolverReasonImportedCallFallback, "", test.symbol)
				if ids := resolution.ExistingCandidateIDs(edge); len(ids) != 0 {
					t.Fatalf("weak fallback revived excluded target: %v", ids)
				}
				edge.Meta[basetypes.MetaImportPath] = candidate.PkgName
				annotateCandidateEvidence(ctx, edge, []*basetypes.Node{candidate}, basetypes.CandidateMatchNameOrPath, basetypes.ResolverReasonImportedCallFallback, candidate.PkgName, test.symbol)
				if ids := resolution.ExistingCandidateIDs(edge); len(ids) != 1 || ids[0] != candidate.ID {
					t.Fatalf("new package evidence was ignored: %v", ids)
				}
			}
		})
	}
}
