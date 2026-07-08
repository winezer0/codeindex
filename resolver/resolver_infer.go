package resolver

import (
	"runtime"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// InferImplements 通过比较方法集检测结构化接口满足关系，并从类型向接口添加
// EdgeImplements 边。返回新增的边数。
func (r *Resolver) InferImplements() int { return r.inferImplements(nil, nil) }

// InferImplementsScoped 仅对类型或接口处于受影响集合中的 (type, interface) 对
// 重新推导 EdgeImplements——供增量重索引使用，以避免全图 type×interface 笛卡尔积。
// 它与全量趟保持添加对等性：一条被推断的边只在其某一端点所在文件被驱逐时才会被丢弃，
// 因此重新检查每个含受影响端点的对，会精确地重新落回被丢弃的边，而幸存者保持不动。
// 空的 scope 映射表示“无受影响项”→ 零工作。
func (r *Resolver) InferImplementsScoped(scopeTypes, scopeIfaces map[string]bool) int {
	return r.inferImplements(scopeTypes, scopeIfaces)
}

func (r *Resolver) inferImplements(scopeTypes, scopeIfaces map[string]bool) int {
	// Step 1: Collect all interfaces with their required method names.
	type ifaceInfo struct {
		id      string
		repo    string
		methods map[string]bool
	}
	var ifaces []ifaceInfo

	for n := range r.graph.NodesByKind(basetypes.KindInterface) {
		if n.Meta == nil {
			continue
		}
		raw, ok := n.Meta["methods"]
		if !ok {
			continue
		}
		// Meta["methods"] may be []string or []any (after JSON round-trip).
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
		ifaces = append(ifaces, ifaceInfo{id: n.ID, repo: n.RepoPrefix, methods: methodSet})
	}

	if len(ifaces) == 0 {
		return 0
	}

	// Step 2: Build map of type ID -> set of method names via EdgeMemberOf edges.
	typeMethods := memberMethodsByType(r.graph)

	// Step 3: For each type, check if its method set satisfies each interface.
	//
	// The (types × interfaces) cross product is embarrassingly parallel —
	// each type's check is independent and the only write is an AddEdge
	// at the end. We chunk types across NumCPU workers, collect pair
	// results into per-worker slices, and apply them serially at the end
	// (AddEdge contends on Graph mutation internally). On large repos
	// like vscode this cuts InferImplements wall time roughly N×.
	type pair struct {
		typeID, ifaceID, filePath string
		line                      int
	}

	typeList := make([]string, 0, len(typeMethods))
	for tid := range typeMethods {
		typeList = append(typeList, tid)
	}

	// Prefetch every type node referenced by EdgeMemberOf in one batch
	// before the workers spin up — on disk backends a per-worker
	// GetNode(typeID) was an N+1 over cgo that the workers' parallelism
	// could not hide.
	typeNodes := r.graph.GetNodesByIDs(typeList)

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
					// Scoped incremental: only re-check pairs touching an
					// affected type or a changed interface.
					if scopeTypes != nil && !scopeTypes[typeID] && !scopeIfaces[iface.id] {
						continue
					}
					// Repo gate: structural method-set matching across
					// repos is almost always coincidental — every type
					// with a `String()` method would "implement" every
					// other repo's Stringer-shaped interface. Only infer
					// implementation when the type and the interface
					// live in the same repo. A genuine cross-repo
					// implementation still surfaces structurally when
					// the type explicitly embeds / names the interface.
					if typeNode.RepoPrefix != iface.repo {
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
			r.graph.AddEdge(&basetypes.Edge{
				From:     p.typeID,
				To:       p.ifaceID,
				Kind:     basetypes.EdgeImplements,
				FilePath: p.filePath,
				Line:     p.line,
			})
			added++
		}
	}

	return added
}

// InferOverrides 从类型与其父类型之间的方法名匹配物化出 EdgeOverrides 边。
// 遍历每个至少有一条 EdgeExtends/EdgeImplements/EdgeComposes 出向边的类型，
// 随后为该类型的每个成员，向父类型上按名匹配的成员发出一条 EdgeOverrides 边。
// 返回新增的边数。
//
// 当父类型边本身是 ast_resolved（提取器在同一编译单元内确认了父类型）时，
// origin 层级为 ast_resolved；当父类型边由名字推断而来（例如上文的 InferImplements）
// 时为 ast_inferred；当父类型边已经是 lsp_resolved/lsp_dispatch 时保持不变
// （LSP 富化路径会用该 origin 直接为 EdgeOverrides 打标）。
//
// 这是 override 推断的 AST 半边——在无 LSP 可用时也能工作。
func (r *Resolver) InferOverrides() int { return r.inferOverrides(nil) }

// InferOverridesScoped 仅对子类型或父类型处于受影响集合中的父类型边行重新推导
// EdgeOverrides（与全量趟保持添加对等性，理由同 InferImplementsScoped）。
// 空 scope → 零工作。
func (r *Resolver) InferOverridesScoped(scope map[string]bool) int { return r.inferOverrides(scope) }

func (r *Resolver) inferOverrides(scope map[string]bool) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Step 1: index methods by their owning type via EdgeMemberOf.
	typeMembers := memberMethodNodesByType(r.graph) // typeID → name → method node
	if len(typeMembers) == 0 {
		return 0
	}

	// Step 2: for every (child → parent) extends/implements/composes
	// edge, walk the child's methods and emit EdgeOverrides where the
	// parent has a same-named method. Skip if the override edge
	// already exists.
	type overridePair struct {
		from, to *basetypes.Node
		origin   string
	}
	var pending []overridePair
	for _, row := range structuralParentEdges(r.graph) {
		if row.FromID == row.ToID {
			continue
		}
		// Scoped incremental: only re-check parent edges touching an affected type.
		if scope != nil && !scope[row.FromID] && !scope[row.ToID] {
			continue
		}
		childMethods := typeMembers[row.FromID]
		parentMethods := typeMembers[row.ToID]
		if len(childMethods) == 0 || len(parentMethods) == 0 {
			continue
		}
		// Origin selection: track the parent edge's confidence into
		// the override edge so blast-radius queries can filter by
		// min_tier consistently.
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
		// Skip when the edge already exists.
		dup := false
		for _, existing := range r.graph.GetOutEdges(p.from.ID) {
			if existing.Kind == basetypes.EdgeOverrides && existing.To == p.to.ID {
				dup = true
				// Upgrade the provenance of the existing override edge
				// through SetEdgeProvenanceBatch so the identity change
				// is counted — a bare existing.Origin write would
				// bypass the revision counter. Batched so a large
				// hierarchy pass commits its provenance bumps in
				// chunks on disk backends.
				if basetypes.OriginRank(existing.Origin) < basetypes.OriginRank(p.origin) {
					provBatch = append(provBatch, graph_store.EdgeProvenanceUpdate{Edge: existing, NewOrigin: p.origin})
				}
				break
			}
		}
		if dup {
			continue
		}
		r.graph.AddEdge(&basetypes.Edge{
			From:            p.from.ID,
			To:              p.to.ID,
			Kind:            basetypes.EdgeOverrides,
			FilePath:        p.from.FilePath,
			Line:            p.from.StartLine,
			Confidence:      1.0,
			ConfidenceLabel: "EXTRACTED",
			Origin:          p.origin,
		})
		added++
	}
	if len(provBatch) > 0 {
		r.graph.SetEdgeProvenanceBatch(provBatch)
	}
	return added
}
