package excludes

// BuiltinFiles contains file patterns that CodeIndex always excludes.
var BuiltinFiles = []string{
	"mcp.json",
	"*.mcp.json",
	"claude_desktop_config.json",
	"*.tmp",
	// Editor temporary/backup files. Vim cycles swap-file suffixes alphabetically
	// (.swp → .swo → .swn → ...); neovim writes .swpx auxiliary files alongside .swp
	// on some platforms.
	"*.swp",
	"*.swo",
	"*.swn",
	"*.swm",
	"*.swpx",
	"*~",
}

// TestPatterns contains opt-in gitignore patterns for common test source files and directories.
// It is intentionally separate from BuiltinPatterns so callers can decide whether tests belong in an index.
var TestPatterns = []string{
	"**/*_test.go",
	"**/src/test/java/**/*.java",
	"**/src/test/**/*.kt",
	"**/*Test.java",
	"**/*Tests.java",
	"**/*.test.js",
	"**/*.test.jsx",
	"**/*.test.ts",
	"**/*.test.tsx",
	"**/*.spec.js",
	"**/*.spec.jsx",
	"**/*.spec.ts",
	"**/*.spec.tsx",
	"**/__tests__/",
	"**/test_*.py",
	"**/*_test.py",
	"**/*_spec.rb",
	"**/spec/**/*_spec.rb",
	"**/*_test.rs",
	"**/*.test.ets",
	"**/test/**/*.jl",
	"**/testdata/",
}
