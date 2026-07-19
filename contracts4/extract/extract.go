// Package extract contains file-local contract extraction.
package extract

import (
	"github.com/winezer0/codeindex/contracts3/cfgscan"
	"github.com/winezer0/codeindex/contracts3/codescan"
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// Input 是单文件契约提取输入。
// 入参包含当前文件源码、语言、parser 已产出的节点和边；提取过程不读取全局 graph。
type Input struct {
	FilePath string
	Source   []byte
	Language string
	Nodes    []*basetypes.Node
	Edges    []*basetypes.Edge
}

// Extractor 定义本文件契约提取器行为。
type Extractor interface {
	Extract(filePath string, src []byte, store memstore.Store) []model.Contract
	SupportedLanguages() []string
}

// BuiltinExtractors 返回内置源码与配置契约提取器。
// 返回值为新切片，调用方可按需过滤或扩展。
func BuiltinExtractors() []Extractor {
	return []Extractor{
		&codescan.HTTPExtractor{},
		&codescan.GRPCExtractor{},
		&codescan.GraphQLExtractor{},
		&codescan.ThriftExtractor{},
		&codescan.HandlerBindExtractor{},
		&cfgscan.DrupalExtractor{},
		&cfgscan.FileBasedExtractor{},
		&cfgscan.GoModExtractor{},
		&cfgscan.OpenAPIExtractor{},
		&cfgscan.PlayExtractor{},
	}
}

// ExtractFile 从当前文件 parser 事实和 fallback 提取器中生成契约。
// 返回值仅包含当前文件契约，不写入全局 graph。
func ExtractFile(input Input, extractors []Extractor) []model.Contract {
	store := memstore.NewMemoryStore(input.Nodes, input.Edges)
	contracts := fromParserEvents(input)
	for _, e := range extractorsOrDefault(extractors) {
		if !supportsLanguage(e, input.Language, input.FilePath) {
			continue
		}
		contracts = append(contracts, e.Extract(input.FilePath, input.Source, store)...)
	}
	return contracts
}

func extractorsOrDefault(extractors []Extractor) []Extractor {
	if len(extractors) > 0 {
		return extractors
	}
	return BuiltinExtractors()
}

func supportsLanguage(e Extractor, lang, filePath string) bool {
	if e == nil {
		return false
	}
	supported := e.SupportedLanguages()
	if len(supported) == 0 || lang == "" {
		return true
	}
	for _, item := range supported {
		if item == lang {
			return true
		}
	}
	return isConfigLikePath(filePath)
}

func isConfigLikePath(filePath string) bool {
	switch {
	case hasSuffix(filePath, ".yml"), hasSuffix(filePath, ".yaml"):
		return true
	case hasSuffix(filePath, ".json"), hasSuffix(filePath, ".proto"):
		return true
	case hasSuffix(filePath, ".thrift"), hasSuffix(filePath, "go.mod"):
		return true
	default:
		return false
	}
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}
