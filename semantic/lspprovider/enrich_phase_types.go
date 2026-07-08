package lspprovider

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/semantic/enrich"
	"github.com/winezer0/codeindex/semantic/lspclient"
	"github.com/winezer0/codeindex/semantic/semtypes"
)

// enrichPhaseTypeHierarchy 执行类型层级查询阶段：遍历 type/interface 节点，补充 extends/implements 和 overrides 边。
func (p *Provider) enrichPhaseTypeHierarchy(g graph_store.Store, loc *nodeLocator, absRoot string, result *semtypes.EnrichResult) {
	for _, n := range g.AllNodes() {
		if n.Kind != basetypes.KindType && n.Kind != basetypes.KindInterface {
			continue
		}
		if !p.languageMatches(n.Language) {
			continue
		}
		handle, err := p.AcquireDoc(absRoot, n.FilePath)
		if err != nil {
			continue
		}
		src := p.GetSource(absRoot, n.FilePath)
		col := identifierColumn(src, n.StartLine, n.Name)
		items, err := p.PrepareTypeHierarchy(absRoot, n.FilePath, n.StartLine-1, col)
		_ = p.ReleaseDoc(handle)
		if err != nil || len(items) == 0 {
			continue
		}
		for _, item := range items {
			supers, _ := p.Supertypes(absRoot, item)
			for _, s := range supers {
				p.linkTypeHierarchy(g, absRoot, loc, n, s, true, result)
			}
			subs, _ := p.Subtypes(absRoot, item)
			for _, s := range subs {
				p.linkTypeHierarchy(g, absRoot, loc, n, s, false, result)
			}
		}
	}
}

// linkTypeHierarchy 将单次类型层级结果写入图。
func (p *Provider) linkTypeHierarchy(g graph_store.Store, absRoot string, loc *nodeLocator, cur *basetypes.Node, other lspclient.TypeHierarchyItem, asSupertype bool, result *semtypes.EnrichResult) {
	if loc == nil || cur == nil || result == nil {
		return
	}
	otherNode := loc.matchTypeHierarchyItem(absRoot, other)
	if otherNode == nil {
		return
	}
	from, to := cur, otherNode
	if !asSupertype {
		from, to = otherNode, cur
	}
	kind := hierarchyRelationKind(from, to)
	if from.ID == to.ID {
		return
	}
	existing := enrich.FindMatchingEdge(g, from.ID, to.ID, kind)
	if existing != nil {
		if basetypes.OriginRank(existing.Origin) < basetypes.OriginRank(basetypes.OriginLSPResolved) {
			enrich.ConfirmEdge(existing, p.Name())
			existing.Origin = basetypes.OriginLSPResolved
			result.EdgesConfirmed++
		}
	} else {
		upgraded := claimByExactName(g, from.ID, kind, to.ID)
		if upgraded == nil {
			upgraded = claimByLineAndName(g, from.ID, kind, to.ID, from.StartLine)
		}
		if upgraded != nil {
			enrich.ConfirmEdge(upgraded, p.Name())
			result.EdgesConfirmed++
		} else {
			enrich.AddSemanticEdge(g, from.ID, to.ID, kind, from.FilePath, from.StartLine, p.Name())
			result.EdgesAdded++
		}
	}
	addOverrideEdges(g, from, to, p.Name(), basetypes.OriginLSPDispatch, result)
}

// hierarchyRelationKind 根据源和目标节点类型确定适当的层级关系类型。
func hierarchyRelationKind(from, to *basetypes.Node) basetypes.EdgeKind {
	if from != nil && to != nil && from.Kind != basetypes.KindInterface && to.Kind == basetypes.KindInterface {
		return basetypes.EdgeImplements
	}
	return basetypes.EdgeExtends
}
