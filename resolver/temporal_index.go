package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// temporalIndex maps (kind, name) to candidate handler nodes plus the
// origin / confidence tier the resolver should stamp on the rewritten
// edge.
type temporalIndex struct {
	// byKindName maps "<kind>::<name>" → handler candidate nodes.
	byKindName map[string][]*basetypes.Node
	// funcExact indexes EXPORTED Go functions / methods by their exact
	// (bare) name — including those WITHOUT the Activity/Workflow suffix and
	// those never passed to worker.Register*. Used only by lookupExactSig,
	// the precision-gated last resort for a PascalCase dispatch whose target
	// is a same-named, unregistered function (the "PascalCase, target in
	// another package/repo" category). Resolution there is gated on an exact
	// name match, a Temporal-shaped signature for the kind, and uniqueness.
	funcExact map[string][]*basetypes.Node
	// funcByName indexes Go functions / methods whose name follows the
	// activity / workflow naming convention (suffix "Activity" /
	// "Workflow"), keyed by bare name. Used as a last-resort, lower-
	// confidence resolution for dispatch to an UNREGISTERED activity —
	// the common case where activity repos hold the functions but the
	// `worker.Register*` calls live in a separate worker-runner (so the
	// register-based byKindName index never sees them). Pattern 2's
	// two-part name resolves here once F1/F2 reduce it to the func name.
	funcByName map[string][]*basetypes.Node
}

// isCrossRepoTestStub reports whether candidate n is a `*_test.go` node in a
// DIFFERENT repo than the dispatching caller. Such a node is, in practice, a
// test mock / fixture of the activity / workflow (a `workflow_test.go` stub),
// not the real cross-repo implementation; matching a dispatch to it mints a
// spurious edge — the one confirmed false positive in the L1 corpus audit (a
// service repo's dispatch resolving to a `*_test.go` stub in an unrelated
// workflow repo). Same-repo test files stay eligible: the overwhelmingly
// common test-workflow → test-activity edge within one package is correct.
// An empty callerRepo or candidate RepoPrefix can't establish the cross-repo
// relation, so the node is left eligible (precision over recall in reverse —
// we only suppress when we are sure both repos are known and differ).
func isCrossRepoTestStub(n *basetypes.Node, callerRepo string) bool {
	if n == nil || callerRepo == "" || n.RepoPrefix == "" || n.RepoPrefix == callerRepo {
		return false
	}
	return strings.HasSuffix(n.FilePath, "_test.go")
}

// eligibleTemporalCandidates drops cross-repo `*_test.go` stub candidates (see
// isCrossRepoTestStub) from a candidate list, returning the input unchanged
// when nothing is suppressed.
func eligibleTemporalCandidates(cands []*basetypes.Node, callerRepo string) []*basetypes.Node {
	if callerRepo == "" {
		return cands
	}
	var out []*basetypes.Node
	suppressed := false
	for _, n := range cands {
		if isCrossRepoTestStub(n, callerRepo) {
			suppressed = true
			continue
		}
		out = append(out, n)
	}
	if !suppressed {
		return cands
	}
	return out
}

func (idx *temporalIndex) lookup(kind, name, callerRepo, callerLang string) (id, origin string, confidence float64) {
	all := eligibleTemporalCandidates(idx.byKindName[kind+"::"+name], callerRepo)
	if len(all) == 0 {
		return "", "", 0
	}
	// Language gate: a Temporal stub call resolves only within its own
	// language. The candidate set co-mingles Go register targets and Java
	// annotation-tagged methods under the same "<kind>::<name>" key with
	// no language tag, so without this gate a Go workflow.ExecuteActivity
	// stub could land on a Java method node when names collide and that
	// Java entry is the unique overall candidate (pickGoTemporalTarget
	// gates language only on the Go register-indexing path, not here). The
	// intentional Java→Go cross-language join is a separate, explicitly
	// cross-language pass, not this same-language stub resolver.
	cands := all
	if callerLang != "" {
		cands = cands[:0:0]
		for _, n := range all {
			if n.Language == callerLang {
				cands = append(cands, n)
			}
		}
		if len(cands) == 0 {
			return "", "", 0
		}
	}
	// Prefer same-repo, then unique overall.
	var sameRepo []*basetypes.Node
	for _, n := range cands {
		if callerRepo != "" && n.RepoPrefix == callerRepo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0].ID, basetypes.OriginASTResolved, 0.9
	}
	if len(sameRepo) == 0 && len(cands) == 1 {
		return cands[0].ID, basetypes.OriginASTResolved, 0.9
	}
	return "", "", 0
}

// lookupConvention resolves a dispatch name to a convention-named Go
// function (suffix "Activity" / "Workflow" matching the kind) when no
// registered handler matched — the unregistered-activity case (Pattern 2
// / Stage 1.2). Returns "" when there's no unambiguous candidate. The
// caller stamps this at a lower (inferred) confidence than a
// register-confirmed match.
//
// callerLang mirrors the same-language gate idx.lookup applies: a Go
// workflow.ExecuteActivity dispatch resolves only to a Go function, never
// to a like-named symbol in another language.
func (idx *temporalIndex) lookupConvention(kind, name, callerRepo, callerLang string) string {
	// Drop cross-repo *_test.go stubs (test mocks of the activity/workflow)
	// the same way the register path does, so a convention match never lands
	// on a cross-repo test fixture.
	cands := eligibleTemporalCandidates(idx.funcByName[name], callerRepo)
	if len(cands) == 0 {
		return ""
	}
	suffix := "Activity"
	if kind == "workflow" {
		suffix = "Workflow"
	}
	var filtered, sameRepo []*basetypes.Node
	for _, n := range cands {
		if !strings.HasSuffix(n.Name, suffix) {
			continue
		}
		if callerLang != "" && n.Language != callerLang {
			continue
		}
		filtered = append(filtered, n)
		if callerRepo != "" && n.RepoPrefix == callerRepo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0].ID
	}
	if len(filtered) == 1 {
		return filtered[0].ID
	}
	return ""
}

// lookupCrossLang is the cross-language fallback for a Temporal consumer
// whose same-language lookup found no handler: it matches a candidate in a
// DIFFERENT language by canonical name (e.g. a Java service that starts a
// Go workflow, or vice-versa). The match is a by-string name across a
// type-system boundary with no compiler guarantee, so it resolves only
// when there is exactly ONE other-language candidate for the name — and
// the caller lands it at the speculative tier. Returns ("", false) when
// the join is absent or ambiguous.
func (idx *temporalIndex) lookupCrossLang(kind, name, callerLang string) (id string, ok bool) {
	all := idx.byKindName[kind+"::"+name]
	if len(all) == 0 || callerLang == "" {
		return "", false
	}
	var other []*basetypes.Node
	for _, n := range all {
		if n != nil && n.Language != callerLang {
			other = append(other, n)
		}
	}
	if len(other) == 1 {
		return other[0].ID, true
	}
	return "", false
}

// signatureMatchesKind reports whether a function's first-parameter type
// POSITIVELY matches the dispatch kind in the Temporal Go SDK convention:
// activities take context.Context, workflows take workflow.Context. It
// requires the expected type to be PRESENT in the signature AND the other
// absent, so it is a strong, precision-positive gate for the exact-name
// fallback (a kind mismatch — an activity dispatch onto a workflow.Context
// function — abstains).
func signatureMatchesKind(n *basetypes.Node, kind string) bool {
	if n == nil {
		return false
	}
	sig, _ := n.Meta["signature"].(string)
	if sig == "" {
		return false
	}
	want, other := "context.Context", "workflow.Context"
	if kind == "workflow" {
		want, other = "workflow.Context", "context.Context"
	}
	return strings.Contains(sig, want) && !strings.Contains(sig, other)
}

// lookupExactSig is the precision-gated last resort for a PascalCase dispatch
// whose target is a same-named function that is neither register-confirmed
// nor convention-suffixed (the "PascalCase, target in another package/repo"
// category). It resolves ONLY when the dispatch name exactly equals an
// exported Go func/method name, that candidate's signature matches the
// dispatch kind (activity → context.Context / workflow → workflow.Context),
// and the match is unique (same-repo preferred, else unique workspace-wide).
// Cross-repo `*_test.go` candidates are dropped. The caller lands the result
// at the speculative, hidden tier. Returns "" otherwise.
func (idx *temporalIndex) lookupExactSig(kind, name, callerRepo string) string {
	cands := idx.funcExact[name]
	if len(cands) == 0 {
		return ""
	}
	var filtered, sameRepo []*basetypes.Node
	for _, n := range cands {
		if n == nil {
			continue
		}
		// Drop a cross-repo test stub: a different-repo candidate living in a
		// _test.go file is almost never the production handler.
		if callerRepo != "" && n.RepoPrefix != "" && n.RepoPrefix != callerRepo &&
			strings.HasSuffix(n.FilePath, "_test.go") {
			continue
		}
		if !signatureMatchesKind(n, kind) {
			continue
		}
		filtered = append(filtered, n)
		if callerRepo != "" && n.RepoPrefix == callerRepo {
			sameRepo = append(sameRepo, n)
		}
	}
	if len(sameRepo) == 1 {
		return sameRepo[0].ID
	}
	if len(filtered) == 1 {
		return filtered[0].ID
	}
	return ""
}
