package rule

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	invalidEndpointRegex = "invalid endpoint regex %q: %w"
	invalidEndpointGlob  = "invalid endpoint glob %q: %w"
)

// EndpointSelector is an immutable compiled regex or glob for rule endpoint names.
type EndpointSelector struct {
	pattern   *regexp.Regexp
	qualified string
}

// CompileEndpointDiscoverySelector preserves catalog expression matching for one-sided call exploration.
// Unlike identity resolution, discovery retains every declared-name match for subsequent analysis.
func CompileEndpointDiscoverySelector(value string) (EndpointSelector, error) {
	selector, pattern, err := CompileEndpointSelector(value)
	if err != nil || pattern {
		return selector, err
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return EndpointSelector{}, nil
	}
	compiled, err := regexp.Compile(value)
	if err == nil {
		return EndpointSelector{pattern: compiled}, nil
	}
	chars := []rune(value)
	for index := range chars {
		if pointerReceiverEnd(chars, index) >= 0 {
			return EndpointSelector{qualified: canonicalReceiverName(value)}, nil
		}
	}
	return EndpointSelector{}, fmt.Errorf(invalidEndpointRegex, value, err)
}

// canonicalReceiverName compares complete receiver identities without pointer decoration.
func canonicalReceiverName(value string) string {
	return strings.NewReplacer("(*", "", "(", "", ")", "", "*", "").Replace(strings.TrimSpace(value))
}

// CompileEndpointSelector identifies explicit regex/glob syntax while preserving literal receiver names.
// The boolean is false for literal names, which must use identity-aware symbol resolution.
func CompileEndpointSelector(value string) (EndpointSelector, bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return EndpointSelector{}, false, nil
	}
	if isExplicitEndpointRegex(value) {
		compiled, err := regexp.Compile(value)
		if err != nil {
			return EndpointSelector{}, true, fmt.Errorf(invalidEndpointRegex, value, err)
		}
		return EndpointSelector{pattern: compiled}, true, nil
	}
	if hasEndpointGlob(value) {
		var expression strings.Builder
		expression.WriteByte('^')
		chars := []rune(value)
		for index := 0; index < len(chars); {
			if closeIndex := pointerReceiverEnd(chars, index); closeIndex >= 0 {
				expression.WriteString(regexp.QuoteMeta(string(chars[index : closeIndex+1])))
				index = closeIndex + 1
				continue
			}
			char := chars[index]
			if char == '*' {
				expression.WriteString(".*")
				index++
				continue
			}
			expression.WriteString(regexp.QuoteMeta(string(char)))
			index++
		}
		expression.WriteByte('$')
		compiled, err := regexp.Compile(expression.String())
		if err != nil {
			return EndpointSelector{}, true, fmt.Errorf(invalidEndpointGlob, value, err)
		}
		return EndpointSelector{pattern: compiled}, true, nil
	}
	return EndpointSelector{}, false, nil
}

// pointerReceiverEnd locates a complete literal receiver without treating its star as a wildcard.
func pointerReceiverEnd(chars []rune, index int) int {
	if chars[index] != '(' || index+1 >= len(chars) || chars[index+1] != '*' {
		return -1
	}
	for end := index + 2; end < len(chars); end++ {
		if chars[end] == ')' {
			return end
		}
	}
	return -1
}

// hasEndpointGlob detects wildcards outside a literal pointer receiver.
func hasEndpointGlob(value string) bool {
	for index := 0; index < len(value); index++ {
		if value[index] == '(' && index+1 < len(value) && value[index+1] == '*' {
			if closeOffset := strings.IndexByte(value[index+2:], ')'); closeOffset >= 0 {
				index += closeOffset + 2
				continue
			}
		}
		if value[index] == '*' {
			return true
		}
	}
	return false
}

// isExplicitEndpointRegex distinguishes explicit regex syntax from qualified literal names.
func isExplicitEndpointRegex(value string) bool {
	if strings.HasPrefix(value, "^") || strings.HasSuffix(value, "$") ||
		strings.Contains(value, ".*") || strings.Contains(value, ".+") ||
		strings.ContainsAny(value, "[]+?|{}") {
		return true
	}
	for _, escape := range []string{`\d`, `\w`, `\s`, `\.`} {
		if strings.Contains(value, escape) {
			return true
		}
	}
	return false
}

// Matches reports whether a compiled selector matches either spelling; literal selectors return false.
func (s EndpointSelector) Matches(name, qualifiedName string) bool {
	if s.qualified != "" {
		return canonicalReceiverName(qualifiedName) == s.qualified
	}
	return s.pattern != nil && (s.pattern.MatchString(qualifiedName) || s.pattern.MatchString(name))
}
