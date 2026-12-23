package queryserv

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// ownerAt requires exact column-aware containment and refuses ambiguous same-line closures.
// The existing line-only enclosing-callable lookup cannot prove this stronger identity contract.
func (reader *chainFactReader) ownerAt(ctx context.Context, target *basetypes.Node) (*basetypes.Node, error) {
	if target.ScopeID == "" || target.FilePath == "" || target.StartLine <= 0 || target.StartCol <= 0 {
		return nil, nil
	}
	nodes, exists := reader.files[target.FilePath]
	if !exists {
		var err error
		nodes, err = readFileNodes(ctx, reader.service.store, target.FilePath)
		if err != nil {
			return nil, err
		}
		reader.files[target.FilePath] = nodes
	}
	var selected *basetypes.Node
	for _, candidate := range nodes {
		if !chainContains(candidate, target) {
			continue
		}
		if selected == nil || chainContains(selected, candidate) && !sameChainRange(selected, candidate) {
			selected = candidate
		}
	}
	if selected == nil {
		return nil, nil
	}
	for _, candidate := range nodes {
		if candidate.ID == selected.ID || !chainContains(candidate, target) {
			continue
		}
		if !chainContains(candidate, selected) || sameChainRange(candidate, selected) {
			return nil, nil
		}
	}
	return selected, nil
}

// chainContains compares complete 1-based UTF-8 source coordinates within an exact scope.
func chainContains(outer, inner *basetypes.Node) bool {
	if outer == nil || !basetypes.IsCallableNodeKind(outer.Kind) || outer.ScopeID == "" ||
		outer.ScopeID != inner.ScopeID || outer.FilePath != inner.FilePath ||
		outer.StartLine <= 0 || outer.StartCol <= 0 || outer.EndLine <= 0 || outer.EndCol <= 0 {
		return false
	}
	endLine, endCol := inner.EndLine, inner.EndCol
	if endLine == 0 {
		endLine, endCol = inner.StartLine, inner.StartCol
	}
	if endCol <= 0 {
		return false
	}
	return chainBefore(outer.StartLine, outer.StartCol, inner.StartLine, inner.StartCol) &&
		chainBefore(endLine, endCol, outer.EndLine, outer.EndCol)
}

// chainBefore reports ordered or equal source coordinates without converting units.
func chainBefore(leftLine, leftCol, rightLine, rightCol int) bool {
	return leftLine < rightLine || leftLine == rightLine && leftCol <= rightCol
}

// sameChainRange detects ambiguous distinct definitions with identical boundaries.
func sameChainRange(left, right *basetypes.Node) bool {
	return left.StartLine == right.StartLine && left.StartCol == right.StartCol && left.EndLine == right.EndLine && left.EndCol == right.EndCol
}
