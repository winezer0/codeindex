package graph_sqlite

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// encodeUnresolvedTarget writes the same target facts through inserts and attribute updates.
func encodeUnresolvedTarget(edge *basetypes.Edge) ([]byte, error) {
	target, unresolved := edge.UnresolvedTargetInfo()
	if !unresolved {
		if edge.UnresolvedTarget != nil && edge.UnresolvedTarget.ID == edge.To {
			return nil, edge.ValidateUnresolvedTarget()
		}
		return nil, nil
	}
	if edge.UnresolvedTarget != nil && edge.UnresolvedTarget.ID == edge.To {
		if err := edge.ValidateUnresolvedTarget(); err != nil {
			return nil, err
		}
	}
	return json.Marshal(target)
}

// decodeUnresolvedTarget rejects invalid facts rather than restoring them from the edge ID.
func decodeUnresolvedTarget(edge *basetypes.Edge, data []byte) error {
	if len(data) == 0 {
		if strings.HasPrefix(edge.To, basetypes.UnresolvedNodePrefix) && basetypes.IsCanonicalUnresolvedTarget(edge.To) {
			return fmt.Errorf("sqlite edge %q: unresolved target facts are missing", edge.To)
		}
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
