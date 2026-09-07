package graph_store

import (
	"errors"

	"github.com/winezer0/parser/basetypes"
)

// ErrMaterializeUnresolvedTarget identifies an attempt to persist an unresolved
// edge target as a graph node.
var ErrMaterializeUnresolvedTarget = errors.New("cannot materialize unresolved target")

// MaterializeResolvedNode converts a resolved edge target into the only Node
// shape that can be persisted. ToNode-only identity extensions are discarded,
// and the ID is always regenerated from the resulting Node fields.
func MaterializeResolvedNode(target basetypes.ToNode) (*basetypes.Node, error) {
	node, err := basetypes.CanonicalNodeFromToNode(target)
	if err != nil {
		return nil, ErrMaterializeUnresolvedTarget
	}
	return node, nil
}

// MaterializeExternalNode canonicalizes and materializes a resolved external target.
func MaterializeExternalNode(target basetypes.ToNode) (*basetypes.Node, error) {
	return MaterializeResolvedNode(basetypes.CanonicalExternalTarget(target))
}
