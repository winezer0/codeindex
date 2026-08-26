package contracts

import (
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// matchEdge constructs a contract matching relationship edge.
func matchEdge(provider, consumer contractmodel.Contract, crossRepo bool) *basetypes.Edge {
	from := contractmodel.ContractNodeID(consumer)
	to := contractmodel.ContractNodeID(provider)
	if from == "" || to == "" || from == to {
		return nil
	}
	origin := provider.Origin
	if origin == "" || basetypes.OriginScore(consumer.Origin) < basetypes.OriginScore(origin) {
		origin = consumer.Origin
	}
	if origin == "" {
		origin = basetypes.OriginTextMatched
	}
	edge := &basetypes.Edge{
		From:       from,
		To:         to,
		Kind:       basetypes.EdgeMatches,
		SourceFile: provider.FilePath,
		Line:       provider.Line,
		Origin:     origin,
		CrossRepo:  crossRepo,
		Vias:       []string{basetypes.ViaContracts},
		Meta: map[string]any{
			basetypes.MetaContractID:     provider.ID,
			basetypes.MetaContractNodeID: to,
			basetypes.MetaType:           string(provider.Type),
			basetypes.MetaRole:           string(provider.Role),
		},
	}
	edge.NormalizeEdge()
	return edge
}
