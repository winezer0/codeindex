package searchcode

import (
	"slices"
	"testing"
)

func TestExpandTermsSplitsIdentifiersAndAddsEquivalents(t *testing.T) {
	terms := expandTerms("auth_login")
	for _, want := range []string{"auth_login", "auth", "authentication", "login"} {
		if !slices.Contains(terms, want) {
			t.Fatalf("terms = %v, want %q", terms, want)
		}
	}
	if len(terms) > maxSearchTerms {
		t.Fatalf("terms = %d, want at most %d", len(terms), maxSearchTerms)
	}
}

func TestExpandTermsKeepsOriginalQueryFirst(t *testing.T) {
	terms := expandTerms("RunCommand")
	if len(terms) == 0 || terms[0] != "RunCommand" {
		t.Fatalf("terms = %v, want original query first", terms)
	}
}

func TestExpandTermsChineseSecurityVocabulary(t *testing.T) {
	for _, test := range []struct {
		query string
		want  string
	}{
		{query: "认证", want: "authentication"},
		{query: "命令注入", want: "command"},
		{query: "路径穿越", want: "path traversal"},
	} {
		t.Run(test.query, func(t *testing.T) {
			terms := expandTerms(test.query)
			if !slices.Contains(terms, test.want) {
				t.Fatalf("expanded terms for %q = %v, want %q", test.query, terms, test.want)
			}
		})
	}
}
