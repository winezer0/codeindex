package synthesis

import "github.com/winezer0/codeindex/pkg/contractmodel"

// Result 保存单文件契约提取结果。
type Result struct {
	Contracts []model.Contract
}

// AddContract 追加单个契约；Result 只作为最终 sink，不补充 parser 上下文。
func (r *Result) AddContract(c model.Contract) {
	r.Contracts = append(r.Contracts, c)
}

// AddContracts 追加一组契约；Result 只作为最终 sink，不补充 parser 上下文。
func (r *Result) AddContracts(contracts []model.Contract) {
	for _, c := range contracts {
		r.AddContract(c)
	}
}
