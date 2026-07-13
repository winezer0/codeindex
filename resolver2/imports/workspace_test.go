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

// TestPickSameWorkspaceFile_PrefersSameWorkspaceCandidate 验证同工作区偏好：一个与两个不同包管理器工作区成员中的目录都匹配的裸导入名称，
// 解析为与导入者同成员的那个候选项。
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

// TestPickSameWorkspaceFile_NilLookupReturnsNil 确认没有工作区查找时函数返回 nil——非工作区仓库无回归。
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

// TestPickSameWorkspaceFile_NoMatchFallsThrough 确认当导入者不属于任何工作区成员时函数返回 nil。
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

// TestPickSameWorkspaceFile_AmbiguousLeavesTieBreak 固定单元契约：当多个候选项共享导入者的工作区时，
// 辅助函数返回 nil，由调用者的现有平局打破机制决定。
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
