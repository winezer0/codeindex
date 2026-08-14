package commentstrip

var hashSyntax = commentSyntax{
	lineMarkers:       []string{"#"},
	quotes:            []string{"\"\"\"", "'''", "\"", "'", "`"},
	docLinePrefixes:   []string{"##"},
	directivePrefixes: []string{"#!", "# type:", "# noqa"},
}

var hashLanguages = []string{
	"py", "python", "python3", "rb", "ruby", "sh", "bash", "shell", "zsh",
	"fish", "pl", "perl", "r", "toml", "yaml", "yml",
}
