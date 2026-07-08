package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// declaredDeps is a CrossWorkspaceDepLookup fixture encoding one
// declared cross-workspace dependency edge: sourceWS "task" may reach
// targetWS "base" via module prefixes "oas-orm" and "shared/lib".
// Every other (sourceWS, targetWS) pair is undeclared → ineligible.
func declaredDeps(sourceWS string) []CrossWorkspaceDepRule {
	if sourceWS == "task" {
		return []CrossWorkspaceDepRule{
			{Workspace: "base", Modules: []string{"oas-orm", "shared/lib"}},
		}
	}
	return nil
}

// TestCrossWorkspaceEligible_SameWorkspaceAlwaysAllowed pins the
// same-workspace short-circuit: when sourceWS == targetWS the boundary
// trivially passes regardless of whether a lookup is wired.
func TestCrossWorkspaceEligible_SameWorkspaceAlwaysAllowed(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	cr.SetCrossWorkspaceDepLookup(strictBoundary()) // declares NO deps

	assert.True(t, cr.crossWorkspaceEligible("task", "task", ""),
		"same workspace must always be eligible, even with a strict boundary")
	assert.True(t, cr.crossWorkspaceEligible("task", "task", "oas-orm"),
		"same workspace must always be eligible for any import path")
}

// TestCrossWorkspaceEligible_LegacyNilLookupPermissive pins the legacy
// fallback: an unwired (nil) lookup means no boundary enforcement, so a
// cross-workspace candidate is always eligible. This is the contract
// callers that haven't plumbed config through rely on.
func TestCrossWorkspaceEligible_LegacyNilLookupPermissive(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	// No SetCrossWorkspaceDepLookup → lookup is nil.

	assert.True(t, cr.crossWorkspaceEligible("task", "base", ""),
		"nil lookup (legacy) must allow cross-workspace function calls")
	assert.True(t, cr.crossWorkspaceEligible("task", "base", "oas-orm"),
		"nil lookup (legacy) must allow cross-workspace imports")
}

// TestCrossWorkspaceEligible_UndeclaredPairRefused pins the hard
// boundary: a strict lookup that declares no deps for the source
// workspace must refuse every cross-workspace candidate.
func TestCrossWorkspaceEligible_UndeclaredPairRefused(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	cr.SetCrossWorkspaceDepLookup(strictBoundary())

	assert.False(t, cr.crossWorkspaceEligible("task", "base", ""),
		"undeclared cross-workspace pair with strict boundary must be refused")
	assert.False(t, cr.crossWorkspaceEligible("task", "base", "oas-orm"),
		"undeclared cross-workspace pair must refuse imports too")
}

// TestCrossWorkspaceEligible_DeclaredFunctionCallAllowed pins the
// non-import edge rule: once the workspace PAIR is declared, a
// function/method call (importPath == "") is allowed regardless of the
// module list — iteration 1 does not gate non-import edges by path.
func TestCrossWorkspaceEligible_DeclaredFunctionCallAllowed(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	cr.SetCrossWorkspaceDepLookup(declaredDeps)

	assert.True(t, cr.crossWorkspaceEligible("task", "base", ""),
		"declared pair must allow a function call (empty import path)")
}

// TestCrossWorkspaceEligible_ExactModuleMatch pins the precise
// import-path equality branch: an import path equal to a declared
// module prefix is allowed.
func TestCrossWorkspaceEligible_ExactModuleMatch(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	cr.SetCrossWorkspaceDepLookup(declaredDeps)

	assert.True(t, cr.crossWorkspaceEligible("task", "base", "oas-orm"),
		"import path exactly equal to a declared module must be allowed")
}

// TestCrossWorkspaceEligible_ModulePrefixMatch pins the prefix branch:
// an import path that is a sub-path of a declared module
// (module + "/") is allowed; the trailing-slash guard prevents a
// false match like module "oas" satisfying import "oas-orm".
func TestCrossWorkspaceEligible_ModulePrefixMatch(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	cr.SetCrossWorkspaceDepLookup(declaredDeps)

	assert.True(t, cr.crossWorkspaceEligible("task", "base", "oas-orm/sub"),
		"import path with a declared-module prefix must be allowed")
	assert.True(t, cr.crossWorkspaceEligible("task", "base", "shared/lib/util"),
		"multi-segment module prefix must match its sub-paths")
}

// TestCrossWorkspaceEligible_ModulePrefixMismatch pins the negative of
// the prefix rule: a declared pair whose module list doesn't cover the
// import path must be refused (the path is not a sub-path of any
// declared module). This is the gate that stops an undeclared import
// from sneaking through a workspace pair declared for other modules.
func TestCrossWorkspaceEligible_ModulePrefixMismatch(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	cr.SetCrossWorkspaceDepLookup(declaredDeps)

	assert.False(t, cr.crossWorkspaceEligible("task", "base", "other-pkg"),
		"declared pair with non-matching module must refuse the import")
	assert.False(t, cr.crossWorkspaceEligible("task", "base", "oas"),
		"prefix guard: 'oas' must NOT match declared module 'oas-orm' (no trailing slash)")
}

// TestCrossWorkspaceEligible_WrongTargetWorkspace pins that a rule for
// a DIFFERENT target workspace does not satisfy the queried pair.
func TestCrossWorkspaceEligible_WrongTargetWorkspace(t *testing.T) {
	g := graph_memory.New()
	cr := NewCrossRepo(g)
	cr.SetCrossWorkspaceDepLookup(declaredDeps) // declares task→base only

	assert.False(t, cr.crossWorkspaceEligible("task", "other", "oas-orm"),
		"a rule for target 'base' must not satisfy target 'other'")
}

// TestCandidateWorkspaceID_PrefersWorkspaceID pins the workspace-id
// precedence: when a node carries an explicit WorkspaceID it wins over
// RepoPrefix (mirrors Contract.EffectiveWorkspace's rule).
func TestCandidateWorkspaceID_PrefersWorkspaceID(t *testing.T) {
	n := &basetypes.Node{WorkspaceID: "task", RepoPrefix: "oas-orm@task"}
	assert.Equal(t, "task", candidateWorkspaceID(n),
		"WorkspaceID must take precedence over RepoPrefix")
}

// TestCandidateWorkspaceID_FallsBackToRepoPrefix pins the fallback:
// a node without WorkspaceID is attributed to its RepoPrefix, so a
// legacy graph (no workspace slugs) still gets a stable boundary key.
func TestCandidateWorkspaceID_FallsBackToRepoPrefix(t *testing.T) {
	n := &basetypes.Node{RepoPrefix: "oas-orm"}
	assert.Equal(t, "oas-orm", candidateWorkspaceID(n),
		"empty WorkspaceID must fall back to RepoPrefix")
}

// TestCandidateWorkspaceID_EmptyNode pins the degenerate case: a node
// carrying neither slug yields "" (eligible only against a source WS
// that is itself empty — the legacy both-empty passes-trivially path).
func TestCandidateWorkspaceID_EmptyNode(t *testing.T) {
	n := &basetypes.Node{}
	assert.Equal(t, "", candidateWorkspaceID(n),
		"node with no slugs must yield empty workspace id")
}

// TestCandidateWorkspaceID_NilSafe pins that a nil candidate (the
// placeholder returned by a failed lookup) does not panic.
func TestCandidateWorkspaceID_NilSafe(t *testing.T) {
	assert.Equal(t, "", candidateWorkspaceID(nil),
		"nil node must yield empty workspace id without panicking")
}
