package contracts2

import (
	"github.com/winezer0/parser/memstore"
)

// globalExtractors 保存所有已注册的契约提取器。
// 各提取器包通过 init() 自动注册。
var globalExtractors []Extractor

// RegisterExtractor 注册一个契约提取器。
// 通常由各提取器包的 init() 自动调用。
func RegisterExtractor(e Extractor) {
	if e == nil {
		return
	}
	globalExtractors = append(globalExtractors, e)
}

// RegisteredExtractors 返回所有已注册的契约提取器列表。
func RegisteredExtractors() []Extractor {
	out := make([]Extractor, len(globalExtractors))
	copy(out, globalExtractors)
	return out
}

// ExtractAll 使用所有已注册的提取器扫描单个文件，返回发现的全部契约。
// store 提供图中所有节点和边的查询能力。
func ExtractAll(filePath string, src []byte, store memstore.Store) []Contract {
	var all []Contract
	for _, e := range globalExtractors {
		all = append(all, e.Extract(filePath, src, store)...)
	}
	return all
}
