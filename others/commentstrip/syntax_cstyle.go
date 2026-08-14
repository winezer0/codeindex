package commentstrip

var cStyleSyntax = commentSyntax{
	lineMarkers:       []string{"//"},
	blockOpen:         "/*",
	blockClose:        "*/",
	quotes:            []string{"\"", "'", "`"},
	docLinePrefixes:   []string{"///", "//!"},
	docBlockPrefixes:  []string{"/**", "/*!"},
	directivePrefixes: []string{"//go:", "// +build"},
}

var cStyleLanguages = []string{
	"c", "h", "cc", "cpp", "cxx", "c++", "cs", "csharp", "dart",
	"go", "golang", "java", "javascript", "js", "jsx", "kotlin", "kt",
	"rust", "rs", "scala", "swift", "typescript", "ts", "tsx", "astro", "svelte",
}

var phpSyntax = commentSyntax{
	lineMarkers:       []string{"//", "#"},
	blockOpen:         "/*",
	blockClose:        "*/",
	quotes:            []string{"\"", "'", "`"},
	docLinePrefixes:   []string{"///", "//!"},
	docBlockPrefixes:  []string{"/**", "/*!"},
	directivePrefixes: []string{"// @", "# @"},
}

var phpLanguages = []string{"php"}
