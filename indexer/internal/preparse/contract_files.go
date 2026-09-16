package preparse

import (
	"path/filepath"
	"strings"
)

const (
	contractLanguageGraphQL = "graphql"
	contractLanguageProto   = "protobuf"
)

// contractSourceLanguage returns the language of contract source files that do not require an AST parser.
func contractSourceLanguage(path string) (string, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".graphql", ".gql":
		return contractLanguageGraphQL, true
	case ".proto":
		return contractLanguageProto, true
	default:
		return "", false
	}
}

// isContractOnlyLanguage determines whether a file should only run the contract scanner.
// IsContractOnlyLanguage reports whether a language is handled by contract scanning only.
func IsContractOnlyLanguage(language string) bool {
	return language == contractLanguageGraphQL || language == contractLanguageProto
}
