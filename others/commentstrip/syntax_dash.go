package commentstrip

var dashSyntax = commentSyntax{
	lineMarkers:     []string{"--"},
	docLinePrefixes: []string{"--!", "---"},
	quotes:          []string{"\"", "'", "`"},
}

var dashLanguages = []string{"ada", "elm"}

var sqlSyntax = commentSyntax{
	lineMarkers: []string{"--"},
	blockOpen:   "/*",
	blockClose:  "*/",
	quotes:      []string{"\"", "'", "`"},
}

var sqlLanguages = []string{"sql"}

var luaSyntax = commentSyntax{
	lineMarkers: []string{"--"},
	longBracket: true,
	quotes:      []string{"\"", "'", "`"},
}

var luaLanguages = []string{"lua"}

var haskellSyntax = commentSyntax{
	lineMarkers:      []string{"--"},
	blockOpen:        "{-",
	blockClose:       "-}",
	nestedBlock:      true,
	quotes:           []string{"\"", "'"},
	docLinePrefixes:  []string{"-- |", "-- ^"},
	docBlockPrefixes: []string{"{-|", "{-^"},
}

var haskellLanguages = []string{"haskell", "hs"}
