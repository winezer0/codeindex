package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDirMatchesImport_ExactEquality pins the equality branch: a
// directory equal to the import path is a match (the single-segment
// import "logger" resolving to a file in a "logger" directory).
func TestDirMatchesImport_ExactEquality(t *testing.T) {
	assert.True(t, dirMatchesImport("logger", "logger"),
		"dir equal to importPath must match")
}

// TestDirMatchesImport_SuffixMatch pins the suffix branch: a directory
// matching the last segment of a slash-separated import path matches.
// This is the common case — `github.com/x/logger` resolving to a file
// under .../logger/.
func TestDirMatchesImport_SuffixMatch(t *testing.T) {
	assert.True(t, dirMatchesImport("logger", "github.com/x/logger"),
		"importPath ending in '/'+dir must match")
	assert.True(t, dirMatchesImport("bindings/go", "tree-sitter-c/bindings/go"),
		"multi-segment dir must match its full suffix in the import path")
}

// TestDirMatchesImport_DirectoryIsSubPathRefused pins the negative of
// the suffix rule: when the candidate directory is a SUB-path of the
// import (dir "logger", import "logger/sub"), the import does NOT end
// in "/logger" so it must not match. Resolving such an import to a file
// in a parent directory would be wrong — the import names a child path.
func TestDirMatchesImport_DirectoryIsSubPathRefused(t *testing.T) {
	assert.False(t, dirMatchesImport("logger", "logger/sub"),
		"dir that is a parent of importPath must NOT match")
}

// TestDirMatchesImport_NoSeparatorNoMatch pins the trailing-slash
// guard: a bare name like "mylogger" must not match dir "logger"
// because the import lacks the "/logger" separator — this is what
// stops "logger" from spuriously matching "mylogger" / "bloglogger".
func TestDirMatchesImport_NoSeparatorNoMatch(t *testing.T) {
	assert.False(t, dirMatchesImport("logger", "mylogger"),
		"dir must not match a longer name without a path separator")
}

// TestDirMatchesImport_EmptyInputs pins the degenerate guards: an
// empty directory or empty import path is never a match, so a
// file with no FilePath can't satisfy any import and vice-versa.
func TestDirMatchesImport_EmptyInputs(t *testing.T) {
	assert.False(t, dirMatchesImport("", "logger"),
		"empty dir must never match")
	assert.False(t, dirMatchesImport("logger", ""),
		"empty importPath must never match")
}

// TestLastPathComponent_Normal pins the common case: the last slash-
// separated segment of a multi-segment path.
func TestLastPathComponent_Normal(t *testing.T) {
	assert.Equal(t, "logger", lastPathComponent("github.com/x/logger"),
		"last component of a multi-segment path")
	assert.Equal(t, "c", lastPathComponent("a/b/c"),
		"last component of a three-segment path")
}

// TestLastPathComponent_NoSeparator pins the single-segment case: a
// path with no slash is its own last component.
func TestLastPathComponent_NoSeparator(t *testing.T) {
	assert.Equal(t, "logger", lastPathComponent("logger"),
		"single-segment path is its own last component")
}

// TestLastPathComponent_Empty pins the degenerate case: an empty path
// yields an empty component (never panics).
func TestLastPathComponent_Empty(t *testing.T) {
	assert.Equal(t, "", lastPathComponent(""),
		"empty path must yield empty component")
}

// TestLastPathComponent_TrailingSlash pins the trailing-slash edge: a
// path ending in a slash splits to a trailing empty segment, so the
// last component is "". Callers that rely on a non-empty result must
// strip trailing slashes upstream.
func TestLastPathComponent_TrailingSlash(t *testing.T) {
	assert.Equal(t, "", lastPathComponent("a/"),
		"trailing slash must yield empty last component")
}
