// Package excludes 提供统一的路径排除匹配器，用于索引器的初始遍历和监听器的事件过滤。
// 模式遵循 .gitignore 语义（通过 go-gitignore）：开头的 '/' 锚定在根目录，
// 结尾的 '/' 限定为目录，'!' 取反，'**' 匹配任意数量的路径段。
package excludes

// Builtin 是 Gortex 始终排除的目录/文件模式超集，无论用户配置如何。
// 它合并了索引器和监听器之前维护的两个不同的硬编码列表。
//
// 用户可以通过在全局、ReposEntry 或工作空间配置中列出 "!pattern" 来重新包含某个条目。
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
	// 包管理器和构建目录（非 JS/非 Go 生态）。
	// 如果没有这些排除项，这些目录会被默认索引，从而用上游代码（如 CocoaPods 的 sqlite3.c —— 15 万+ 行）
	// 污染图数据，而用户无法对这些代码进行操作。这些名称是明确的 —— 没有第一方项目会使用
	// `Pods/` 或 `.dart_tool/` 等名称存放自己的源码。
	"Pods/",       // CocoaPods (iOS/macOS)
	".gradle/",    // Gradle build cache (Android/JVM)
	".bundle/",    // Ruby Bundler cache
	".dart_tool/", // Dart/Flutter build cache
	".pub-cache/", // Dart global pub cache, occasionally vendored
	"*.tmp",
	// 编辑器临时/备份文件。Vim 按字母顺序循环交换文件后缀（.swp → .swo → .swn → ...）；
	// neovim 在某些平台上会在 .swp 旁边写入 .swpx 辅助文件。
	"*.swp",
	"*.swo",
	"*.swn",
	"*.swm",
	"*.swpx",
	"*~",
}
