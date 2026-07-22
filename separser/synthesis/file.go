package synthesis

import "github.com/winezer0/parser/basetypes"

// AppendFile extracts single-file contracts and appends them to the parsing result.
func AppendFile(filePath, lang string, src []byte, result *basetypes.ExtractionResult, pc *basetypes.ParserContext) {
	if result == nil {
		return
	}
	contracts := ExtractFile(Input{
		FilePath: filePath,
		Source:   src,
		Language: lang,
		Nodes:    result.Nodes,
		Edges:    result.Edges,
		Context:  pc,
	}, nil)
	Append(result, contracts)
}
