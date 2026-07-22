// Package routeguard provides path classification, distinguishing HTTP route paths from filesystem/config paths.
package routeguard

import (
	"regexp"
	"strings"
)

var (
	dotFileRe    = regexp.MustCompile(`\.[a-zA-Z]{2,5}$`)
	windowsRe    = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	schemeRe     = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*(:/{1,2}|:\\\\)`)
	absoluteRe   = regexp.MustCompile(`^(/usr|/var|/etc|/home|/opt|/tmp|/bin|/srv|/root|/mnt|/media|/lib|/proc|/sys)[\\/]`)
	relativeRe   = regexp.MustCompile(`^\.\.?[\\/]`)
	apiVersionRe = regexp.MustCompile(`^/api/v\d+\.\d+/`)
)

// knownAPIPrefixes defines the whitelist of known API path prefixes.
var knownAPIPrefixes = []string{
	"/api", "/v1", "/v2", "/v3",
	"/health", "/ready", "/healthz", "/readyz",
	"/metrics", "/status", "/ping",
	"/swagger", "/openapi", "/actuator", "/graphql",
}

// IsHTTPPath determines whether a given string looks like an HTTP route path.
// Returns true if it should be treated as an HTTP contract, false if it should be ignored (file/config/static resource path).
func IsHTTPPath(path string) bool {
	return IsHTTPPathWithConfidence(path) >= 0.5
}

// IsHTTPPathWithConfidence returns the confidence score (0.0-1.0) that a path is an HTTP route.
// Used for fuzzy judgment scenarios; callers may discard when confidence is below threshold.
func IsHTTPPathWithConfidence(path string) float64 {
	if strings.TrimSpace(path) == "" {
		return 0
	}

	if isDefinitelyNotHTTP(path) {
		return 0
	}

	if isDefinitelyHTTP(path) {
		return 1
	}
	if strings.HasPrefix(path, "/") {
		return 0.7
	}

	return fuzzyScore(path)
}

// isDefinitelyNotHTTP quickly excludes non-HTTP paths.
func isDefinitelyNotHTTP(path string) bool {
	if path == "/" {
		return false
	}

	last := len(path) - 1
	if last >= 0 && path[last] == '/' {
		return true
	}

	if last >= 0 && path[last] == '.' {
		return true
	}

	if schemeRe.MatchString(path) {
		return true
	}

	if windowsRe.MatchString(path) {
		return true
	}

	if relativeRe.MatchString(path) {
		return true
	}

	if absoluteRe.MatchString(path) {
		return true
	}

	if hasFileExtension(path) {
		return true
	}

	return false
}

// isDefinitelyHTTP quickly confirms HTTP paths.
func isDefinitelyHTTP(path string) bool {
	if path == "/" {
		return true
	}

	if !strings.HasPrefix(path, "/") {
		return false
	}

	if hasRESTParam(path) {
		return true
	}

	if hasQueryString(path) {
		return true
	}

	if hasKnownAPIPrefix(path) {
		return true
	}

	return false
}

// hasFileExtension detects whether the last segment of a path contains a file extension.
func hasFileExtension(path string) bool {
	lastSlash := strings.LastIndexAny(path, "/\\")
	tail := path
	if lastSlash >= 0 {
		tail = path[lastSlash+1:]
	}
	if tail == "" || strings.HasPrefix(tail, ".") {
		return len(tail) > 1
	}
	return dotFileRe.MatchString(tail)
}

// hasRESTParam detects whether the path contains REST parameter markers.
func hasRESTParam(path string) bool {
	return strings.ContainsAny(path, "{<") || strings.Contains(path, ":")
}

// hasQueryString detects whether the path contains a query string.
func hasQueryString(path string) bool {
	return strings.Contains(path, "?")
}

// hasKnownAPIPrefix matches against known API path prefixes.
func hasKnownAPIPrefix(path string) bool {
	for _, prefix := range knownAPIPrefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// fuzzyScore provides a confidence score for ambiguous paths.
func fuzzyScore(path string) float64 {
	if apiVersionRe.MatchString(path) {
		return 0.7
	}

	if !strings.Contains(path, "/") && len(path) <= 30 {
		return 0.3
	}

	return 0.0
}
