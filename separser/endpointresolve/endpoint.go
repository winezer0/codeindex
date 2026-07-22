// Package endpointresolve provides file-level endpoint path expression resolution.
package endpointresolve

import (
	"strings"
	"unicode"
)

// Resolver defines the path resolver interface.
type Resolver interface {
	// ResolveConst resolves the constant value by identifier name.
	// Returns empty string if not found.
	ResolveConst(name string) (value string, ok bool)
}

// ResolvePath resolves an endpoint path string.
// Supports three forms:
//   - String literal: "/api/users" -> "/api/users"
//   - Identifier reference: "userPath" -> look up constant value via Resolver
//   - Composite literal: returns the original expression (as fallback)
func ResolvePath(raw string, resolver Resolver) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	if quoted, ok := unwrapQuote(trimmed); ok {
		return quoted
	}

	if strings.Contains(trimmed, "/") {
		return trimmed
	}

	if isCompositeLiteral(trimmed) {
		return trimmed
	}

	if isIdentifier(trimmed) {
		if resolver != nil {
			if value, found := resolver.ResolveConst(trimmed); found {
				return value
			}
		}
		return ""
	}

	return trimmed
}

// unwrapQuote removes matching quotes from both ends of a string and returns the unwrapped result.
// Supports double and single quotes; returns false when quotes do not match.
func unwrapQuote(s string) (string, bool) {
	if len(s) < 2 {
		return "", false
	}
	first, last := s[0], s[len(s)-1]
	if first != last {
		return "", false
	}
	if first == '"' || first == '\'' {
		return s[1 : len(s)-1], true
	}
	return "", false
}

// isIdentifier determines whether a string is a valid identifier.
// Identifiers consist of letters, digits, and underscores, and do not start with a digit.
func isIdentifier(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !(unicode.IsLetter(r) || r == '_') {
				return false
			}
		} else {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
				return false
			}
		}
	}
	return true
}

// isCompositeLiteral determines whether an expression is a composite literal.
// Contains operator characteristic characters such as struct construction, address-of, and Map literals.
func isCompositeLiteral(s string) bool {
	for _, r := range s {
		switch r {
		case '&', '{', '}', ':', '[', ']':
			return true
		}
	}
	return false
}

// ExtractPathFromArgs extracts the first string literal from function call arguments as the path.
// Example: publish("order.created", data) -> "order.created"
func ExtractPathFromArgs(argsStr string) (path string, ok bool) {
	start := strings.IndexAny(argsStr, `"'`)
	if start < 0 {
		return "", false
	}
	quote := argsStr[start]
	end := strings.IndexByte(argsStr[start+1:], quote)
	if end < 0 {
		return "", false
	}
	return argsStr[start+1 : start+1+end], true
}
