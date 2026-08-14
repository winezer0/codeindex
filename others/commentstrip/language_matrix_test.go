package commentstrip

import (
	"strings"
	"testing"
)

func TestRegisteredLanguageAliases(t *testing.T) {
	for language, syntax := range languageSyntax {
		language, syntax := language, syntax
		t.Run(language, func(t *testing.T) {
			var source string
			switch {
			case syntax.blockOpen != "":
				source = "value " + syntax.blockOpen + " removed " + syntax.blockClose + "\n"
			case len(syntax.lineMarkers) > 0:
				source = "value " + syntax.lineMarkers[0] + " removed\n"
			default:
				t.Fatalf("language %q has no comment marker", language)
			}
			got := mustStrip(t, source, language, Options{})
			if strings.Contains(got, "removed") {
				t.Fatalf("alias did not use its registered syntax: %q", got)
			}
		})
	}
}

func TestRegisteredLanguageFilenameAliases(t *testing.T) {
	cases := map[string]string{
		"main.go":    "// removed\nvalue\n",
		"config.yml": "# removed\nvalue: 1\n",
		"query.sql":  "-- removed\nselect 1\n",
		"page.html":  "<!-- removed -->\n<span>ok</span>\n",
	}
	for filename, source := range cases {
		filename, source := filename, source
		t.Run(filename, func(t *testing.T) {
			got := mustStrip(t, source, filename, Options{})
			if strings.Contains(got, "removed") {
				t.Fatalf("filename alias did not strip comments: %q", got)
			}
		})
	}
}
