// Package excludes provides a unified path exclusion matcher for the indexer's initial
// walk and the watcher's event filtering. Patterns follow .gitignore semantics (via
// go-gitignore): a leading '/' anchors to the root, a trailing '/' restricts to
// directories, '!' negates, and '**' matches any number of path segments.
package excludes

// Builtin is the superset of directory/file patterns that Gortex always excludes,
// regardless of user configuration. It merges two separate hardcoded lists previously
// maintained by the indexer and the watcher.
//
// Users can re-include an entry by listing "!pattern" in global, ReposEntry, or
// workspace configuration.
var Builtin = []string{
	".git/",
	".hg/",
	".svn/",
	".terraform/",
	".gortex-cache/",
	".gortex/", // Gortex's per-repo state dir (quarantine, merkle tree)
	".claude/",
	".kiro/",
	"node_modules/",
	"vendor/",
	".venv/",
	"venv/",
	"__pycache__/",
	".mypy_cache/",
	".tox/",
	".next/",
	"target/",
	"build/",
	"bin/",
	"obj/",
	"dist/",
	// Package manager and build directories (non-JS / non-Go ecosystems).
	// Without these exclusions, these directories would be indexed by default, polluting
	// the graph with upstream code (e.g. CocoaPods' sqlite3.c — 150k+ lines) that users
	// cannot act on. These names are unambiguous — no first-party project ships its own
	// source under names like `Pods/` or `.dart_tool/`.
	"Pods/",       // CocoaPods (iOS/macOS)
	".gradle/",    // Gradle build cache (Android/JVM)
	".bundle/",    // Ruby Bundler cache
	".dart_tool/", // Dart/Flutter build cache
	".pub-cache/", // Dart global pub cache, occasionally vendored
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
