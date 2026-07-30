package contracts

import (
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

const viaContracts = "contracts"

// matchEdge constructs a contract matching relationship edge.
func matchEdge(provider, consumer contractmodel.Contract, crossRepo bool) *basetypes.Edge {
	from := contractmodel.ContractNodeID(consumer)
	to := contractmodel.ContractNodeID(provider)
	if from == "" || to == "" || from == to {
		return nil
	}
	confidence := provider.Confidence
	if consumer.Confidence > 0 && (confidence == 0 || consumer.Confidence < confidence) {
		confidence = consumer.Confidence
	}
	if confidence == 0 {
		confidence = 0.85
	}
	edge := &basetypes.Edge{
		From:       from,
		To:         to,
		Kind:       basetypes.EdgeMatches,
		SourceFile: provider.FilePath,
		Line:       provider.Line,
		Confidence: confidence,
		Origin:     basetypes.OriginTierByEdge(basetypes.EdgeMatches, confidence, ""),
		CrossRepo:  crossRepo,
		Via:        viaContracts,
		Meta: map[string]any{
			basetypes.MetaContractID:     provider.ID,
			basetypes.MetaContractNodeID: to,
			basetypes.MetaType:           string(provider.Type),
			basetypes.MetaRole:           string(provider.Role),
			basetypes.MetaCrossRepo:      crossRepo,
		},
	}
	edge.NormalizeEdge()
	return edge
}
