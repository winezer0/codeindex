package queryserv

import (
	"path"
	"strings"
)

func patternMatchesValue(pattern, value string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || value == "" {
		return false
	}
	if value == pattern {
		return true
	}
	matched, _ := path.Match(pattern, value)
	return matched
}
