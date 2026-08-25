package synthesis

import (
	"sort"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

type contractBindingStatus string

const (
	contractBindingResolved  contractBindingStatus = "resolved"
	contractBindingAmbiguous contractBindingStatus = "ambiguous"
	contractBindingNotFound  contractBindingStatus = "not_found"
	contractBindingInvalid   contractBindingStatus = "invalid"
)

type contractSymbolBinding struct {
	ID         string
	Status     contractBindingStatus
	Candidates []string
	Reason     string
}

func bindContractSymbol(c contractmodel.Contract, nodes []*basetypes.Node) contractSymbolBinding {
	if c.SymbolID == "" {
		return contractSymbolBinding{Status: contractBindingInvalid, Reason: "missing_symbol_id"}
	}
	var exact []string
	var qualified []string
	for _, node := range nodes {
		if node == nil || node.Kind == basetypes.KindContract || node.ID == "" {
			continue
		}
		if node.ID == c.SymbolID {
			exact = append(exact, node.ID)
			continue
		}
		if node.QualName == c.SymbolID && contractScopeMatches(c, node) {
			qualified = append(qualified, node.ID)
		}
	}
	if len(exact) == 1 {
		return contractSymbolBinding{ID: exact[0], Status: contractBindingResolved}
	}
	if len(exact) > 1 {
		return ambiguousBinding(exact, "duplicate_source_id")
	}
	if len(qualified) == 1 {
		return contractSymbolBinding{ID: qualified[0], Status: contractBindingResolved}
	}
	if len(qualified) > 1 {
		return ambiguousBinding(qualified, "multiple_qualified_sources")
	}
	return contractSymbolBinding{Status: contractBindingNotFound, Reason: "source_node_not_found"}
}

func ambiguousBinding(ids []string, reason string) contractSymbolBinding {
	sort.Strings(ids)
	return contractSymbolBinding{Status: contractBindingAmbiguous, Candidates: ids, Reason: reason}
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
