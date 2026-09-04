package graph_memory

import (
	"github.com/winezer0/parser/basetypes"
)

// edgeIdentityError is the error struct for edge identity inconsistency.
// It records the first edge whose outgoing and incoming views diverge during VerifyEdgeIdentities,
// along with the reason for the inconsistency.
type edgeIdentityError struct {
	edge   *basetypes.Edge // The edge instance with the anomaly.
	reason string          // Description of the inconsistency.
}

// Error implements the Go standard error interface, assembling the full error message.
// Output format: edge identity inconsistent (reason): source node ID -edge kind-> target node ID
func (e *edgeIdentityError) Error() string {
	return "edge identity inconsistent (" + e.reason + "): " +
		e.edge.From + " -" + string(e.edge.Kind) + "-> " + e.edge.To
}
