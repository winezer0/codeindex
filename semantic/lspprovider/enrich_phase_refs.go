package lspprovider

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/semantic/semtypes"
)

// enrichPhaseReferences 执行引用确认阶段：对低置信边做 references 查询，确认已有边或补充新的 references 边。
func (p *Provider) enrichPhaseReferences(g graph_store.Store, loc *nodeLocator, absRoot string, targets []enrichTarget, result *semtypes.EnrichResult) {
	for _, t := range targets {
		toNode := g.GetNode(t.edge.To)
		if toNode == nil {
			continue
		}
		handle, err := p.AcquireDoc(absRoot, toNode.FilePath)
		if err != nil {
			continue
		}
		src := p.GetSource(absRoot, toNode.FilePath)
		col := identifierColumn(src, toNode.StartLine, toNode.Name)
		refs, err := p.FindReferences(absRoot, toNode.FilePath, toNode.StartLine-1, col, false)
		_ = p.ReleaseDoc(handle)
		if err != nil || len(refs) == 0 {
			continue
		}
		p.applyReferenceLocations(g, loc, absRoot, t.node, t.edge, toNode, refs, result)
	}
}

// findEdgeSourceNode 通过 locator 从边信息中定位源节点。
func findEdgeSourceNode(g graph_store.Store, loc *nodeLocator, e *basetypes.Edge) *basetypes.Node {
	if loc == nil || e == nil {
		return nil
	}
	n := loc.matchPathRangeName(e.FilePath, e.Line, e.Line, e.From)
	if n == nil {
		n = g.GetNode(e.From)
	}
	return n
}
