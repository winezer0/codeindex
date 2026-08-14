package commentstrip

var jsonSyntax = commentSyntax{
	lineMarkers: []string{"//"},
	blockOpen:   "/*",
	blockClose:  "*/",
	quotes:      []string{"\""},
}

var jsonLanguages = []string{"jsonc", "json5"}
