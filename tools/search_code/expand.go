package searchcode

import (
	"strings"
	"unicode"
)

const maxSearchTerms = 8

func expandTerms(query string) []string {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	terms := []string{query}
	for _, token := range splitIdentifier(query) {
		if len([]rune(token)) < 2 {
			continue
		}
		if !strings.EqualFold(token, query) {
			terms = appendUnique(terms, token)
		}
		for _, equivalent := range equivalentTerms[strings.ToLower(token)] {
			terms = appendUnique(terms, equivalent)
			if len(terms) == maxSearchTerms {
				break
			}
		}
		if len(terms) == maxSearchTerms {
			break
		}
	}
	return terms
}

func splitIdentifier(value string) []string {
	var words []string
	var current []rune
	runes := []rune(value)
	flush := func() {
		if len(current) > 0 {
			words = appendUnique(words, string(current))
			current = nil
		}
	}
	for index, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if len(current) > 0 && unicode.IsUpper(r) && unicode.IsLower(runes[index-1]) {
			flush()
		}
		current = append(current, r)
	}
	flush()
	return words
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if strings.EqualFold(existing, value) {
			return values
		}
	}
	return append(values, value)
}
