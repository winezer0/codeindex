package languages

import (
	"regexp"

	crystalforest "github.com/alexaandru/go-sitter-forest/crystal"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/forest"
)

// Crystal migration: walker (with per-language map for `class_def`,
// `module_def`, `struct_def`, `method_def`) covers the structural
// shape. `require "path"` import edges are the only Crystal idiom
// the walker can't categorise.
var crystalRequireRe = regexp.MustCompile(`(?m)^\s*require\s+"([^"]+)"`)

type CrystalExtractor struct {
	forest *forest.Extractor
}

func NewCrystalExtractor() *CrystalExtractor {
	return &CrystalExtractor{
		forest: forest.New("crystal", []string{".cr"}, crystalforest.GetLanguage, crystalforest.GetQuery),
	}
}

func (e *CrystalExtractor) Language() string     { return "crystal" }
func (e *CrystalExtractor) Extensions() []string { return []string{".cr"} }

func (e *CrystalExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	res, err := e.forest.Extract(filePath, src)
	if err != nil {
		return nil, err
	}
	for _, m := range crystalRequireRe.FindAllSubmatchIndex(src, -1) {
		mod := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		res.Edges = append(res.Edges, &basetypes.Edge{
			From: filePath, To: "unresolved::import::" + mod,
			Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
		})
	}
	return res, nil
}

var _ basetypes.Extractor = (*CrystalExtractor)(nil)
