// Package indexpath defines the request-specific CodeIndex cache paths.
package indexpath

import (
	"path/filepath"
	"strings"
)

const (
	DefaultFileName      = "codeindex.sqlite"
	IncludeTestsFileName = "codeindex.with-tests.sqlite"
)

// FileName returns the cache filename for one test-file policy.
func FileName(includeTestFiles bool) string {
	if includeTestFiles {
		return IncludeTestsFileName
	}
	return DefaultFileName
}

// Path returns the cache path for one repository and test-file policy.
func Path(codeRoot string, includeTestFiles bool) string {
	return filepath.Join(codeRoot, FileName(includeTestFiles))
}

// IsFileName reports whether name is a supported CodeIndex cache filename.
func IsFileName(name string) bool {
	return strings.EqualFold(name, DefaultFileName) || strings.EqualFold(name, IncludeTestsFileName)
}
