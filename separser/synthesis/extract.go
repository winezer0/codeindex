// Package synthesis combines file-level supplementary extraction results into contract nodes and edges.
package synthesis

import (
	"context"
	"github.com/winezer0/codeindex/separser/cfgscan"
	"github.com/winezer0/codeindex/separser/codescan"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// Input is the single-file contract extraction input.
// It contains the current file source code, language, and the nodes and edges already produced by the parser; the extraction process does not read the global graph.
type Input struct {
	FilePath string
	Source   []byte
	Language string
	Nodes    []*basetypes.Node
	Edges    []*basetypes.Edge
	Context  *basetypes.ParserContext
}

// Extractor defines the single-file contract extractor behavior.
type Extractor interface {
	Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract
	SupportedLanguages() []string
}

var defaultExtractors = []Extractor{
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

// BuiltinExtractors returns built-in source code and config contract extractors.
// The return value is a new slice; callers can filter or extend as needed.
func BuiltinExtractors() []Extractor {
	result := make([]Extractor, len(defaultExtractors))
	copy(result, defaultExtractors)
	return result
}

// ExtractFile generates contracts from the current file parser events and fallback extractors.
// The return value only contains the current file contracts; it does not write to the global graph.
func ExtractFile(ctx context.Context, input Input, extractors []Extractor) []contractmodel.Contract {
	store := memstore.NewMemoryStore(input.Nodes, input.Edges)
	result := &Result{}
	result.AddContracts(applyParserContextToContracts(fromParserEvents(input), input.Context))
	for _, e := range extractorsOrDefault(extractors) {
		if !supportsLanguage(e, input.Language, input.FilePath) {
			continue
		}
		result.AddContracts(applyParserContextToContracts(e.Extract(ctx, input.FilePath, input.Source, store), input.Context))
	}
	contracts := mergeContracts(result.Contracts)
	for i := range contracts {
		contracts[i].Language = input.Language
	}
	return finalizeContracts(input, contracts)
}

func applyParserContextToContracts(contracts []contractmodel.Contract, pc *basetypes.ParserContext) []contractmodel.Contract {
	if pc == nil {
		return contracts
	}
	out := make([]contractmodel.Contract, 0, len(contracts))
	for _, c := range contracts {
		contractmodel.ApplyParserContextToContract(&c, pc)
		out = append(out, c)
	}
	return out
}

func extractorsOrDefault(extractors []Extractor) []Extractor {
	if len(extractors) > 0 {
		return extractors
	}
	return defaultExtractors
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
	case hasSuffix(filePath, ".graphql"), hasSuffix(filePath, ".gql"):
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
