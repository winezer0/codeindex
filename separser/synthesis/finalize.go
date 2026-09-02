package synthesis

import (
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/codeindex/separser/endpointresolve"
	"github.com/winezer0/codeindex/separser/routeguard"
	"github.com/winezer0/parser/basetypes"
)

// finalizeContracts performs path resolution and false-positive filtering on single-file contracts.
func finalizeContracts(input Input, contracts []contractmodel.Contract) []contractmodel.Contract {
	resolver := endpointresolve.NewNodeResolver(input.FilePath, input.Nodes)
	contracts = resolveHTTPPaths(contracts, resolver)
	contracts, _ = routeguard.FilterHTTPPaths(contracts)
	return contracts
}
func resolveHTTPPaths(contracts []contractmodel.Contract, resolver endpointresolve.Resolver) []contractmodel.Contract {
	for i := range contracts {
		if contracts[i].Type != contractmodel.ContractHTTP {
			continue
		}
		raw, _ := contracts[i].Meta[basetypes.MetaPath].(string)
		resolved := endpointresolve.ResolvePath(raw, resolver)
		if resolved == "" {
			continue
		}
		contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(methodOf(contracts[i]), resolved)
		if host, _ := contracts[i].Meta[basetypes.MetaHTTPHost].(string); host != "" {
			contractID = contractmodel.BuildHTTPConsumerContractID(methodOf(contracts[i]), canonicalPath, host)
		}
		contracts[i].ID = contractID
		contracts[i].Meta[basetypes.MetaPath] = canonicalPath
		contracts[i].Meta[basetypes.MetaContractID] = contractID
		if len(paramNames) > 0 {
			contracts[i].Meta[basetypes.MetaPathParams] = paramNames
		}
	}
	return contracts
}
func methodOf(c contractmodel.Contract) string {
	method, _ := c.Meta[basetypes.MetaMethod].(string)
	if method == "" {
		return "ANY"
	}
	return method
}
