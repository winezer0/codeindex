// Package synthesis 将文件级补充提取结果合成为契约节点和边。
package synthesis

import (
	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/codeindex/separser/cfgscan"
	"github.com/winezer0/codeindex/separser/codescan"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// Input 鏄崟鏂囦欢濂戠害鎻愬彇杈撳叆銆?// 鍏ュ弬鍖呭惈褰撳墠鏂囦欢婧愮爜銆佽瑷€銆乸arser 宸蹭骇鍑虹殑鑺傜偣鍜岃竟锛涙彁鍙栬繃绋嬩笉璇诲彇鍏ㄥ眬 graph銆?
type Input struct {
	FilePath string
	Source   []byte
	Language string
	Nodes    []*basetypes.Node
	Edges    []*basetypes.Edge
	Context  *basetypes.ParserContext
}

// Extractor 瀹氫箟鏈枃浠跺绾︽彁鍙栧櫒琛屼负銆?
type Extractor interface {
	Extract(filePath string, src []byte, store memstore.Store) []model.Contract
	SupportedLanguages() []string
}

// BuiltinExtractors 杩斿洖鍐呯疆婧愮爜涓庨厤缃绾︽彁鍙栧櫒銆?// 杩斿洖鍊间负鏂板垏鐗囷紝璋冪敤鏂瑰彲鎸夐渶杩囨护鎴栨墿灞曘€?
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

// ExtractFile 浠庡綋鍓嶆枃浠?parser 浜嬪疄鍜?fallback 鎻愬彇鍣ㄤ腑鐢熸垚濂戠害銆?// 杩斿洖鍊间粎鍖呭惈褰撳墠鏂囦欢濂戠害锛屼笉鍐欏叆鍏ㄥ眬 graph銆?
func ExtractFile(input Input, extractors []Extractor) []model.Contract {
	store := memstore.NewMemoryStore(input.Nodes, input.Edges)
	result := &Result{}
	result.AddContracts(applyParserContextToContracts(fromParserEvents(input), input.Context))
	for _, e := range extractorsOrDefault(extractors) {
		if !supportsLanguage(e, input.Language, input.FilePath) {
			continue
		}
		result.AddContracts(applyParserContextToContracts(e.Extract(input.FilePath, input.Source, store), input.Context))
	}
	return finalizeContracts(input, result.Contracts)
}

func applyParserContextToContracts(contracts []model.Contract, pc *basetypes.ParserContext) []model.Contract {
	if pc == nil {
		return contracts
	}
	out := make([]model.Contract, 0, len(contracts))
	for _, c := range contracts {
		model.ApplyParserContextToContract(&c, pc)
		out = append(out, c)
	}
	return out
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
