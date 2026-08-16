package crossrepo

import (
	"path"
	"strings"
)

// canonicalGraphPath normalizes logical graph paths independently of the host OS.
func canonicalGraphPath(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
}

// canonicalGraphDir returns the slash-normalized directory of a logical graph path.
func canonicalGraphDir(value string) string {
	return path.Dir(canonicalGraphPath(value))
}
