package indexer

import (
	"path/filepath"
	"strings"
)

const (
	contractLanguageGraphQL = "graphql"
	contractLanguageProto   = "protobuf"
)

// contractSourceLanguage 返回无需 AST parser 的契约源文件语言。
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

// isContractOnlyLanguage 判断文件是否只运行契约扫描器。
func isContractOnlyLanguage(language string) bool {
	return language == contractLanguageGraphQL || language == contractLanguageProto
}
