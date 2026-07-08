package contracts

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/prequery"
	gosrc "github.com/winezer0/parser/tsitter/golang"
)

// ParseTreeForLang produces a fresh ParseTree for src using the
// grammar registered for lang. Returns nil if the language doesn't
// have a grammar Phase 1 supports — currently only "go". Used by the
// indexer's incremental re-walk path (extractContracts) which doesn't
// have a tree from the language extractor.
//
// The caller must Release() the returned tree when done.
func ParseTreeForLang(lang string, src []byte) basetypes.ParseTreeHandle {
	if lang != "go" || len(src) == 0 {
		return nil
	}
	tree, err := prequery.ParseFile(src, gosrc.GetLanguage())
	if err != nil || tree == nil {
		return nil
	}
	return pipeline.NewParseTree(tree, src, "go")
}
