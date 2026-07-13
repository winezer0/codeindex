package passes

import (
	"runtime"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// InferImplementsPass 是接口实现推断的命名包装。
var InferImplementsPass core.Resolver = core.NewNamedResolver(
	"infer-implements",
	core.ResolverFunc(InferImplements),
)

// InferOverridesPass 是方法重写推断的命名包装。
var InferOverridesPass core.Resolver = core.NewNamedResolver(
	"infer-overrides",
	core.ResolverFunc(InferOverrides),
)

// InferImplements 通过比较方法集检测结构化接口满足关系，从类型向接口添加 EdgeImplements 边。
func InferImplements(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	return inferImplements(g, nil, nil)
}

// inferImplements 是 InferImplements 的内部实现，scope 参数用于增量重索引。
func inferImplements(g graph_store.Store, scopeTypes, scopeIfaces map[string]bool) int {
	type ifaceInfo struct {
		id      string
		repo    string
		methods map[string]bool
	}
	var ifaces []ifaceInfo

	for n := range g.NodesByKind(basetypes.KindInterface) {
		if n.Meta == nil {
			continue
		}
		raw, ok := n.Meta["methods"]
		if !ok {
			continue
		}
		methodSet := make(map[string]bool)
		switch v := raw.(type) {
		case []string:
			for _, m := range v {
				methodSet[m] = true
			}
		case []any:
			for _, m := range v {
				if s, ok := m.(string); ok {
					methodSet[s] = true
				}
			}
		}
		if len(methodSet) == 0 {
			continue
		}
		ifaces = append(ifaces, ifaceInfo{id: n.ID, repo: n.PkgName, methods: methodSet})
	}

	if len(ifaces) == 0 {
		return 0
	}

	typeMethods := memberMethodsByType(g)

	type pair struct {
		typeID, ifaceID, filePath string
		line                      int
	}

	typeList := make([]string, 0, len(typeMethods))
	for tid := range typeMethods {
		typeList = append(typeList, tid)
	}

	typeNodes := g.GetNodesByIDs(typeList)

	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	if workers > len(typeList) {
		workers = len(typeList)
	}
	if workers == 0 {
		return 0
	}

	results := make([][]pair, workers)
	var wg sync.WaitGroup
	chunk := (len(typeList) + workers - 1) / workers
	for w := 0; w < workers; w++ {
		start := w * chunk
		end := start + chunk
		if end > len(typeList) {
			end = len(typeList)
		}
		if start >= end {
			continue
		}
		wg.Add(1)
		go func(idx int, slice []string) {
			defer wg.Done()
			var out []pair
			for _, typeID := range slice {
				methods := typeMethods[typeID]
				typeNode := typeNodes[typeID]
				if typeNode == nil || (typeNode.Kind != basetypes.KindType && typeNode.Kind != basetypes.KindInterface) {
					continue
				}
				for _, iface := range ifaces {
					if iface.id == typeID {
						continue
					}
					if scopeTypes != nil && !scopeTypes[typeID] && !scopeIfaces[iface.id] {
						continue
					}
					if typeNode.PkgName != iface.repo {
						continue
					}
					satisfies := true
					for m := range iface.methods {
						if !methods[m] {
							satisfies = false
							break
						}
					}
					if satisfies {
						out = append(out, pair{
							typeID:   typeID,
							ifaceID:  iface.id,
							filePath: typeNode.FilePath,
							line:     typeNode.StartLine,
						})
					}
				}
			}
			results[idx] = out
		}(w, typeList[start:end])
	}
	wg.Wait()

	added := 0
	for _, chunkResults := range results {
		for _, p := range chunkResults {
			g.AddEdge(&basetypes.Edge{
				From:       p.typeID,
				To:         p.ifaceID,
				Kind:       basetypes.EdgeImplements,
				SourceFile: p.filePath,
				Line:       p.line,
			})
			added++
		}
	}

	return added
}

// InferOverrides 从类型与其父类型之间的方法名匹配物化出 EdgeOverrides 边。
func InferOverrides(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	return inferOverrides(g, nil)
}

func inferOverrides(g graph_store.Store, scope map[string]bool) int {
	typeMembers := memberMethodNodesByType(g)
	if len(typeMembers) == 0 {
		return 0
	}

	type overridePair struct {
		from, to *basetypes.Node
		origin   string
	}
	var pending []overridePair
	for _, row := range structuralParentEdges(g) {
		if row.FromID == row.ToID {
			continue
		}
		if scope != nil && !scope[row.FromID] && !scope[row.ToID] {
			continue
		}
		childMethods := typeMembers[row.FromID]
		parentMethods := typeMembers[row.ToID]
		if len(childMethods) == 0 || len(parentMethods) == 0 {
			continue
		}
		origin := basetypes.OriginASTInferred
		if row.Origin == basetypes.OriginASTResolved {
			origin = basetypes.OriginASTResolved
		} else if rank := basetypes.OriginRank(row.Origin); rank >= basetypes.OriginRank(basetypes.OriginLSPDispatch) {
			origin = row.Origin
		}
		for name, cm := range childMethods {
			pm, ok := parentMethods[name]
			if !ok || pm.ID == cm.ID {
				continue
			}
			pending = append(pending, overridePair{from: cm, to: pm, origin: origin})
		}
	}

	added := 0
	var provBatch []graph_store.EdgeProvenanceUpdate
	for _, p := range pending {
		dup := false
		for _, existing := range g.GetOutEdges(p.from.ID) {
			if existing.Kind == basetypes.EdgeOverrides && existing.To == p.to.ID {
				dup = true
				if basetypes.OriginRank(existing.Origin) < basetypes.OriginRank(p.origin) {
					provBatch = append(provBatch, graph_store.EdgeProvenanceUpdate{Edge: existing, NewOrigin: p.origin})
				}
				break
			}
		}
		if dup {
			continue
		}
		g.AddEdge(&basetypes.Edge{
			From:            p.from.ID,
			To:              p.to.ID,
			Kind:            basetypes.EdgeOverrides,
			SourceFile:      p.from.FilePath,
			Line:            p.from.StartLine,
			Confidence:      1.0,
			ConfidenceLabel: "EXTRACTED",
			Origin:          p.origin,
		})
		added++
	}
	if len(provBatch) > 0 {
		g.SetEdgeProvenanceBatch(provBatch)
	}
	return added
}
