package commentstrip

var markupSyntax = commentSyntax{
	blockOpen:  "<!--",
	blockClose: "-->",
	quotes:     []string{"\"", "'"},
}

var markupLanguages = []string{"html", "htm", "xml"}
