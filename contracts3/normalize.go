// Package contracts3 provides HTTP path normalization.
package contracts3

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// NormalizeHTTPPath normalizes an HTTP path by ensuring leading slash and removing trailing slash.
func NormalizeHTTPPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}

// NormalizeHTTPPathWithParams normalizes HTTP path and returns original param names.
func NormalizeHTTPPathWithParams(path string) (string, []string) {
	return basetypes.NormalizeRoutePath(path)
}
