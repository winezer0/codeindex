package synthesis

import (
	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/codeindex/separser/synthesis/endpointresolve"
	"github.com/winezer0/codeindex/separser/synthesis/routeguard"
	"github.com/winezer0/parser/basetypes"
)

// finalizeContracts 对单文件契约执行路径解析和误报过滤。
func finalizeContracts(input Input, contracts []model.Contract) []model.Contract {
	resolver := endpointresolve.NewNodeResolver(input.FilePath, input.Nodes)
	contracts = resolveHTTPPaths(contracts, resolver)
	contracts, _ = routeguard.FilterHTTPPaths(contracts)
	return contracts
}

func resolveHTTPPaths(contracts []model.Contract, resolver endpointresolve.Resolver) []model.Contract {
	for i := range contracts {
		if contracts[i].Type != model.ContractHTTP {
			continue
		}
		raw, _ := contracts[i].Meta[basetypes.MetaPath].(string)
		resolved := endpointresolve.ResolvePath(raw, resolver)
		if resolved == "" {
			continue
		}
		contractID, canonicalPath, paramNames := model.MakeHTTPContractID(methodOf(contracts[i]), resolved)
		contracts[i].ID = contractID
		contracts[i].Meta[basetypes.MetaPath] = canonicalPath
		contracts[i].Meta[basetypes.MetaContractID] = contractID
		if len(paramNames) > 0 {
			contracts[i].Meta[basetypes.MetaPathParams] = paramNames
		}
	}
	return contracts
}

func methodOf(c model.Contract) string {
	method, _ := c.Meta[basetypes.MetaMethod].(string)
	if method == "" {
		return "ANY"
	}
	return method
}
