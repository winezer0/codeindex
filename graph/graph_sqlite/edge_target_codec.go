package graph_sqlite

import (
	"encoding/json"
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// encodeUnresolvedTarget writes the same target facts through inserts and attribute updates.
func encodeUnresolvedTarget(edge *basetypes.Edge) ([]byte, error) {
	target := edge.UnresolvedTarget
	if target == nil || target.ID != edge.To {
		return nil, nil
	}
	if err := edge.ValidateUnresolvedTarget(); err != nil {
		return nil, err
	}
	return json.Marshal(target)
}

// decodeUnresolvedTarget rejects invalid facts rather than restoring them from the edge ID.
func decodeUnresolvedTarget(edge *basetypes.Edge, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	var target *basetypes.ToNode
	if err := json.Unmarshal(data, &target); err != nil {
		return fmt.Errorf("sqlite edge %q unresolved target: %w", edge.To, err)
	}
	if target == nil {
		return fmt.Errorf("sqlite edge %q: null unresolved target facts", edge.To)
	}
	edge.UnresolvedTarget = target
	return edge.ValidateUnresolvedTarget()
}
