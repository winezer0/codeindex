package synthesis

import (
	"sort"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

type contractSymbolBinding struct {
	ID         string
	Provider   *basetypes.Node
	Status     basetypes.ContractBindingStatus
	Candidates []string
	Reason     string
}

func bindContractSymbol(c contractmodel.Contract, nodes []*basetypes.Node) contractSymbolBinding {
	if c.SymbolID == "" {
		return contractSymbolBinding{Status: basetypes.ContractBindingInvalid, Reason: "missing_symbol_id"}
	}
	var exact, qualified []*basetypes.Node
	for _, node := range nodes {
		if node == nil || node.Kind == basetypes.KindContract || node.ID == "" {
			continue
		}
		if node.ID == c.SymbolID {
			exact = append(exact, node)
			continue
		}
		if node.QualName == c.SymbolID && contractScopeMatches(c, node) {
			qualified = append(qualified, node)
		}
	}
	if len(exact) == 1 {
		return contractSymbolBinding{ID: exact[0].ID, Provider: exact[0], Status: basetypes.ContractBindingResolved}
	}
	if len(exact) > 1 {
		return ambiguousNodeBinding(exact, "duplicate_source_id")
	}
	if len(qualified) == 1 {
		return contractSymbolBinding{ID: qualified[0].ID, Provider: qualified[0], Status: basetypes.ContractBindingResolved}
	}
	if len(qualified) > 1 {
		return ambiguousNodeBinding(qualified, "multiple_qualified_sources")
	}
	return contractSymbolBinding{Status: basetypes.ContractBindingNotFound, Reason: "source_node_not_found"}
}

// ambiguousNodeBinding preserves all candidate identities without selecting an owner.
func ambiguousNodeBinding(nodes []*basetypes.Node, reason string) contractSymbolBinding {
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		ids = append(ids, node.ID)
	}
	sort.Strings(ids)
	return contractSymbolBinding{Status: basetypes.ContractBindingAmbiguous, Candidates: ids, Reason: reason}
}
func contractScopeMatches(c contractmodel.Contract, node *basetypes.Node) bool {
	if c.WorkspaceID != "" && node.WorkspaceID != "" && c.WorkspaceID != node.WorkspaceID {
		return false
	}
	if c.ProjectID != "" && node.ProjectID != "" && c.ProjectID != node.ProjectID {
		return false
	}
	if c.RepoPrefix != "" && node.RepoPrefix != "" && c.RepoPrefix != node.RepoPrefix {
		return false
	}
	return true
}
