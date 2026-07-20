// Package synthesis 将文件级补充提取结果合成为契约节点和边。
package synthesis

import (
	"github.com/winezer0/codeindex/pkg/contractgraph"
	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// Append 灏?Contract 杞崲涓?KindContract 鑺傜偣鍜屾湰鏂囦欢 provides/consumes 杈广€?// 鍏ュ弬 result 涓哄綋鍓嶆枃浠惰В鏋愮粨鏋滐紝contracts 涓烘彁鍙栧埌鐨勫绾︼紱鏃犺繑鍥炲€硷紝鐩存帴杩藉姞鍒?result銆?
func Append(result *basetypes.ExtractionResult, contracts []model.Contract) {
	if result == nil {
		return
	}
	for i := range contracts {
		appendOne(result, contracts[i])
	}
}

func appendOne(result *basetypes.ExtractionResult, c model.Contract) {
	if c.ID == "" {
		return
	}
	result.AddNode(contractgraph.Node(c))
	for _, edge := range contractgraph.SymbolEdges(c) {
		result.AddEdge(edge)
	}
}
