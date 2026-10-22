package contractmodel

import "github.com/winezer0/parser/basetypes"

// BindProvider records a provider confirmed by the caller's binding process.
// Classification follows the bound declaration, not the contract's protocol or file path.
func BindProvider(contract, provider *basetypes.Node) {
	if contract == nil || provider == nil || provider.ID == "" || contract.Kind != basetypes.KindContract ||
		contract.Meta[basetypes.MetaRole] != string(RoleProvider) {
		return
	}
	contract.Meta[basetypes.MetaSymbolID] = provider.ID
	contract.Meta[basetypes.MetaContractBindingStatus] = string(basetypes.ContractBindingResolved)
	delete(contract.Meta, basetypes.MetaContractBindingReason)
	delete(contract.Meta, basetypes.MetaContractBindingCandidates)
	if contract.ModuleClass == basetypes.ModuleUnknown {
		contract.ModuleClass = provider.ModuleClass
	}
}
