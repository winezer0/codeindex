package synthesis

import "github.com/winezer0/codeindex/pkg/contractmodel"

// Result holds the single-file contract extraction results.
type Result struct {
	Contracts []model.Contract
}

// AddContract appends a single contract; Result only serves as the final sink and does not supplement parser context.
func (r *Result) AddContract(c model.Contract) {
	r.Contracts = append(r.Contracts, c)
}

// AddContracts appends a group of contracts; Result only serves as the final sink and does not supplement parser context.
func (r *Result) AddContracts(contracts []model.Contract) {
	for _, c := range contracts {
		r.AddContract(c)
	}
}
