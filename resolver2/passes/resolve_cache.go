// Package passes 提供 resolver2 的后处理 pass 插件。
//
// resolve_cache.go 包含查找缓存预热和缓存查询辅助方法。
package passes

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// warmLookupCache 批量预加载节点 ID 和名称查找。
func warmLookupCache(g graph_store.Store, ctx *ResolveContext, pending []*basetypes.Edge) {
	if len(pending) == 0 {
		return
	}
	idSet := make(map[string]struct{}, len(pending)*2)
	nameSet := make(map[string]struct{}, len(pending))
	qualNameSet := make(map[string]struct{})

	for _, e := range pending {
		if e == nil {
			continue
		}
		if e.From != "" {
			idSet[e.From] = struct{}{}
		}
		if name := identifierFromTarget(repoutils.UnresolvedName(e.To)); name != "" {
			nameSet[name] = struct{}{}
		}
		if rt := edgeReceiverType(e); rt != "" {
			nameSet[rt] = struct{}{}
		}
		if t := repoutils.UnresolvedName(e.To); strings.HasPrefix(t, "import::") {
			if qn := strings.TrimPrefix(t, "import::"); qn != "" {
				qualNameSet[qn] = struct{}{}
			}
		}
	}

	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	names := make([]string, 0, len(nameSet))
	for n := range nameSet {
		names = append(names, n)
	}

	ctx.nodeByID = g.GetNodesByIDs(ids)
	ctx.nodesByName = g.FindNodesByNames(names)

	if ctx.nodesByName == nil {
		ctx.nodesByName = make(map[string][]*basetypes.Node, len(nameSet))
	}
	for n := range nameSet {
		if _, ok := ctx.nodesByName[n]; !ok {
			ctx.nodesByName[n] = nil
		}
	}

	// 将名称查找结果折叠进 ID 缓存
	if ctx.nodeByID == nil && len(ctx.nodesByName) > 0 {
		ctx.nodeByID = make(map[string]*basetypes.Node, len(ctx.nodesByName))
	}
	for _, hits := range ctx.nodesByName {
		for _, n := range hits {
			if n == nil || n.ID == "" {
				continue
			}
			if _, ok := ctx.nodeByID[n.ID]; !ok {
				ctx.nodeByID[n.ID] = n
			}
		}
	}

	// 预热 import qual-name 缓存
	if len(qualNameSet) > 0 {
		qns := make([]string, 0, len(qualNameSet))
		for q := range qualNameSet {
			qns = append(qns, q)
		}
		ctx.nodesByQualName = g.GetNodesByQualNames(qns)
		if ctx.nodesByQualName == nil {
			ctx.nodesByQualName = make(map[string]*basetypes.Node, len(qualNameSet))
		}
		for q := range qualNameSet {
			if _, ok := ctx.nodesByQualName[q]; !ok {
				ctx.nodesByQualName[q] = nil
			}
		}
	}
}

// getNode 从缓存或 store 查找节点。
func (ctx *ResolveContext) getNode(g graph_store.Store, id string) *basetypes.Node {
	if id == "" {
		return nil
	}
	if ctx.nodeByID != nil {
		if n, ok := ctx.nodeByID[id]; ok {
			return n
		}
	}
	return g.GetNode(id)
}

// findNodesByName 从缓存或 store 查找节点。
func (ctx *ResolveContext) findNodesByName(g graph_store.Store, name string) []*basetypes.Node {
	if name == "" {
		return nil
	}
	if ctx.nodesByName != nil {
		if hits, ok := ctx.nodesByName[name]; ok {
			return hits
		}
	}
	return g.FindNodesByName(name)
}

// findNodesByNameInRepo 从缓存或 store 查找指定仓库内的节点。
func (ctx *ResolveContext) findNodesByNameInRepo(g graph_store.Store, name, repo string) []*basetypes.Node {
	if name == "" {
		return nil
	}
	if ctx.nodesByName != nil {
		if hits, ok := ctx.nodesByName[name]; ok {
			var out []*basetypes.Node
			for _, n := range hits {
				if n != nil && n.PkgName == repo {
					out = append(out, n)
				}
			}
			return out
		}
	}
	return g.FindNodesByNameInRepo(name, repo)
}

// getNodeByQualName 从缓存或 store 按限定名查找。
func (ctx *ResolveContext) getNodeByQualName(g graph_store.Store, qualName string) *basetypes.Node {
	if qualName == "" {
		return nil
	}
	if ctx.nodesByQualName != nil {
		if n, ok := ctx.nodesByQualName[qualName]; ok {
			return n
		}
	}
	return g.GetNodeByQualName(qualName)
}
