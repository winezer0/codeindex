package synthesis

import (
	"github.com/winezer0/codeindex/separser/contractmodel"
)

// Result holds the single-file contract extraction results.
type Result struct {
	Contracts []contractmodel.Contract
}

// AddContract appends a single contract; Result only serves as the final sink and does not supplement parser context.
func (r *Result) AddContract(c contractmodel.Contract) {
	r.Contracts = append(r.Contracts, c)
}

// AddContracts appends a group of contracts; Result only serves as the final sink and does not supplement parser context.
func (r *Result) AddContracts(contracts []contractmodel.Contract) {
	for _, c := range contracts {
		r.AddContract(c)
	}
}
