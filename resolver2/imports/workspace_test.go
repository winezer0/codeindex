package imports

import (
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// memberOf builds a WorkspaceMembership that derives a file's
// workspace-member id from the leading two path segments — the test
// stand-in for the indexer's manifest-driven membership index.
func memberOf(filePath string) string {
	parts := strings.Split(filePath, "/")
	if len(parts) >= 2 && parts[0] == "packages" {
		return parts[0] + "/" + parts[1]
	}
	return ""
}

// TestPickSameWorkspaceFile_PrefersSameWorkspaceCandidate verifies the
// same-workspace preference: a bare import name that matches a
// directory in two different package-manager workspace members
// resolves to the candidate sharing the importer's own member.
func TestPickSameWorkspaceFile_PrefersSameWorkspaceCandidate(t *testing.T) {
	caller := "packages/app/src/main.ts"
	candidates := []*basetypes.Node{
		{ID: "packages/app/logger/index.ts", Kind: basetypes.KindFile, FilePath: "packages/app/logger/index.ts", Language: "typescript"},
		{ID: "packages/admin/logger/index.ts", Kind: basetypes.KindFile, FilePath: "packages/admin/logger/index.ts", Language: "typescript"},
	}

	got := PickSameWorkspaceFile(memberOf, caller, candidates)

	if got == nil || got.ID != "packages/app/logger/index.ts" {
		t.Errorf("expected packages/app/logger/index.ts, got %v", got)
	}
}

// TestPickSameWorkspaceFile_NilLookupReturnsNil confirms that
// without a workspace lookup the function returns nil — no regression
// for non-workspace repos.
func TestPickSameWorkspaceFile_NilLookupReturnsNil(t *testing.T) {
	caller := "src/main.ts"
	candidates := []*basetypes.Node{
		{ID: "vendor/logger/index.ts", Kind: basetypes.KindFile, FilePath: "vendor/logger/index.ts", Language: "typescript"},
	}

	got := PickSameWorkspaceFile(nil, caller, candidates)

	if got != nil {
		t.Errorf("expected nil with no workspace lookup, got %v", got)
	}
}

// TestPickSameWorkspaceFile_NoMatchFallsThrough confirms that when
// the importer belongs to no workspace member the function returns nil.
func TestPickSameWorkspaceFile_NoMatchFallsThrough(t *testing.T) {
	// Importer is outside every `packages/*` member directory.
	caller := "tools/cli/main.ts"
	candidates := []*basetypes.Node{
		{ID: "packages/app/logger/index.ts", Kind: basetypes.KindFile, FilePath: "packages/app/logger/index.ts", Language: "typescript"},
	}

	got := PickSameWorkspaceFile(memberOf, caller, candidates)

	if got != nil {
		t.Errorf("importer outside any workspace member should return nil, got %v", got)
	}
}

// TestPickSameWorkspaceFile_AmbiguousLeavesTieBreak pins the unit
// contract: when several candidates share the importer's workspace the
// helper returns nil so the caller's existing tie-break decides.
func TestPickSameWorkspaceFile_AmbiguousLeavesTieBreak(t *testing.T) {
	caller := "packages/app/src/main.ts"
	candidates := []*basetypes.Node{
		{ID: "packages/app/a/logger.ts", Kind: basetypes.KindFile, FilePath: "packages/app/a/logger.ts"},
		{ID: "packages/app/b/logger.ts", Kind: basetypes.KindFile, FilePath: "packages/app/b/logger.ts"},
	}
	if got := PickSameWorkspaceFile(memberOf, caller, candidates); got != nil {
		t.Errorf("two candidates in the importer's workspace should be ambiguous, got %q", got.ID)
	}

	// A single same-workspace candidate among decoys resolves cleanly.
	candidates = []*basetypes.Node{
		{ID: "packages/admin/logger.ts", Kind: basetypes.KindFile, FilePath: "packages/admin/logger.ts"},
		{ID: "packages/app/logger.ts", Kind: basetypes.KindFile, FilePath: "packages/app/logger.ts"},
	}
	got := PickSameWorkspaceFile(memberOf, caller, candidates)
	if got == nil || got.ID != "packages/app/logger.ts" {
		t.Errorf("expected the packages/app candidate, got %v", got)
	}
}
