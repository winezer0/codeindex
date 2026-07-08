package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// depIndexFixture builds a CrossRepoResolver whose depModuleIndex is
// pre-populated exactly as buildDepModuleIndex would (entries sorted
// longest-module-path-first within each repo). Two repos are seeded:
//   - "task" owns modules "oas-orm/v2", "oas-orm", "shared/lib"
//   - "base" owns module "shared/lib"
//
// Node IDs are unique so the returned node is identifiable by ID string
// in the assertions below (string assertions, per the test convention).
func depIndexFixture(t *testing.T) *CrossRepoResolver {
	t.Helper()
	cr := NewCrossRepo(graph_memory.New())
	mk := func(id string) *basetypes.Node { return &basetypes.Node{ID: id} }
	cr.depModuleIndex = map[string][]depModuleEntry{
		"task": {
			{modulePath: "oas-orm/v2", node: mk("dep::oas-orm/v2")},
			{modulePath: "oas-orm", node: mk("dep::oas-orm")},
			{modulePath: "shared/lib", node: mk("dep::shared/lib")},
		},
		"base": {
			{modulePath: "shared/lib", node: mk("dep::base/shared/lib")},
		},
	}
	return cr
}

// TestLookupDepModule_ExactMatch pins the equality branch: an import
// path equal to a declared module resolves to that module's dep node.
func TestLookupDepModule_ExactMatch(t *testing.T) {
	cr := depIndexFixture(t)
	n := cr.lookupDepModule("task", "oas-orm")
	if assert.NotNil(t, n, "exact module match must resolve") {
		assert.Equal(t, "dep::oas-orm", n.ID,
			"exact match must return the matching module's dep node")
	}
}

// TestLookupDepModule_PrefixMatch pins the prefix branch: an import
// path that is a sub-path of a declared module (module + "/")
// resolves to that module's dep node.
func TestLookupDepModule_PrefixMatch(t *testing.T) {
	cr := depIndexFixture(t)
	n := cr.lookupDepModule("task", "oas-orm/sub/pkg")
	if assert.NotNil(t, n, "sub-path of a declared module must resolve") {
		assert.Equal(t, "dep::oas-orm", n.ID,
			"prefix match must return the declared module's dep node")
	}
}

// TestLookupDepModule_LongestPrefixWins pins the longest-prefix rule:
// when two declared modules are both prefixes of the import path
// ("oas-orm" and "oas-orm/v2" both prefix "oas-orm/v2/thing"), the
// LONGEST one wins. This relies on buildDepModuleIndex sorting entries
// longest-first; the fixture mimics that order so the first match is
// the longest.
func TestLookupDepModule_LongestPrefixWins(t *testing.T) {
	cr := depIndexFixture(t)
	n := cr.lookupDepModule("task", "oas-orm/v2/thing")
	if assert.NotNil(t, n, "longest-prefix candidate must resolve") {
		assert.Equal(t, "dep::oas-orm/v2", n.ID,
			"longest declared module must win over a shorter prefix")
	}
}

// TestLookupDepModule_PrefixGuard pins the trailing-slash guard: a
// declared module "oas" must NOT satisfy import "oas-orm" because the
// import does not start with "oas/" — it starts with "oas-". Without
// the guard, "oas" would prefix-match every "oas-*" package.
func TestLookupDepModule_PrefixGuard(t *testing.T) {
	cr := depIndexFixture(t)
	// Add a short module "oas" that would spuriously prefix "oas-orm"
	// without the trailing-slash guard.
	cr.depModuleIndex["task"] = append([]depModuleEntry{
		{modulePath: "oas", node: &basetypes.Node{ID: "dep::oas"}},
	}, cr.depModuleIndex["task"]...)
	n := cr.lookupDepModule("task", "oas-orm")
	if assert.NotNil(t, n, "'oas-orm' must still resolve to the real module") {
		assert.Equal(t, "dep::oas-orm", n.ID,
			"prefix guard: 'oas' must not match import 'oas-orm' (no trailing slash)")
	}
}

// TestLookupDepModule_WrongRepoScoping pins the repo-scoping rule: a
// module declared in repo "task" must not satisfy an import in repo
// "base" even when the module path matches. Cross-repo dep lookups
// are always scoped to the importing file's own go.mod.
func TestLookupDepModule_WrongRepoScoping(t *testing.T) {
	cr := depIndexFixture(t)
	// "shared/lib" is declared in BOTH repos but with different nodes.
	n := cr.lookupDepModule("base", "shared/lib")
	if assert.NotNil(t, n, "declared module in the queried repo must resolve") {
		assert.Equal(t, "dep::base/shared/lib", n.ID,
			"must return the dep node scoped to the queried repo, not another repo's")
	}
	assert.Nil(t, cr.lookupDepModule("other", "shared/lib"),
		"a repo with no declared modules must return nil")
}

// TestLookupDepModule_NoMatch pins the negative: an import path that
// no declared module covers returns nil (the caller then falls through
// to external).
func TestLookupDepModule_NoMatch(t *testing.T) {
	cr := depIndexFixture(t)
	assert.Nil(t, cr.lookupDepModule("task", "unrelated-pkg"),
		"an import covered by no declared module must return nil")
}

// TestLookupDepModule_EmptyIndex pins the no-index path: a resolver
// whose depModuleIndex was never built (nil) returns nil for any
// query without panicking — the per-repo map lookup on a nil map
// yields nil and the range is a no-op.
func TestLookupDepModule_EmptyIndex(t *testing.T) {
	cr := NewCrossRepo(graph_memory.New())
	assert.Nil(t, cr.lookupDepModule("task", "oas-orm"),
		"nil depModuleIndex must return nil without panicking")
}
