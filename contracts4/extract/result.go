package extract

import (
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
)

// Result 保存单文件契约提取结果及只读 parser 上下文。
type Result struct {
	Contracts []model.Contract
	Context   *basetypes.ParserContext `json:"-"`
}

// AddContract 追加单个契约并自动补充 parser 上下文。
// 入参为契约；返回值为空。
func (r *Result) AddContract(c model.Contract) {
	model.ApplyParserContextToContract(&c, r.Context)
	r.Contracts = append(r.Contracts, c)
}

// AddContracts 追加一组契约并自动补充 parser 上下文。
// 入参为契约列表；返回值为空。
func (r *Result) AddContracts(contracts []model.Contract) {
	for _, c := range contracts {
		r.AddContract(c)
	}
}
