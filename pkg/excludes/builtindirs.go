package excludes

// BuiltinDirs contains directory patterns that CodeIndex always excludes.
//
// Users can re-include an entry by listing "!pattern" in global, ReposEntry, or
// workspace configuration.
var BuiltinDirs = []string{
	//codegraph
	".gortex-cache/",
	".gortex/", // Gortex's per-repo state dir (quarantine, merkle tree)
	".codegraph/",
	//code
	".git/",
	".hg/",
	".svn/",
	".terraform/",
	//ai
	".kiro/",
	".omo/",
	".claude/",
	".codex/",
	".openai/",
	".agent/",
	//cache
	".tmp/",
	".gocache/",
	".cache/",
	"__pycache__/",
	".parcel-cache/",
	".sass-cache/",
	".mypy_cache/",
	".pytest_cache/",
	".ruff_cache/",
	//modules
	"node_modules/",
	"vendor/",
	"venv/",
	".venv/",
	".tox/",
	".next/",
	".turbo/",
	".nyc_output/",
	".npm/",
	".pnpm-store/",
	//build
	"target/",
	"build/",
	"bin/",
	"obj/",
	"dist/",
	//other
	"Pods/",       // CocoaPods (iOS/macOS)
	".gradle/",    // Gradle build cache (Android/JVM)
	".bundle/",    // Ruby Bundler cache
	".dart_tool/", // Dart/Flutter build cache
	".pub-cache/", // Dart global pub cache, occasionally vendored
}
