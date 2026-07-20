package synthesis

import "github.com/winezer0/parser/basetypes"

// AppendFile 提取单文件契约并追加到解析结果中。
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
