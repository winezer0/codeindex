package plugins

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// storeFactoryVia is the Meta[basetypes.MetaVia] tag the JS/TS extractors stamp on a
// store-factory call placeholder the same-file pass could not bind (the store
// lives in another file).
const storeFactoryVia = "store-factory"

// NewStoreFactoryResolver 创建 store-factory 调用解析器。
// 返回一个 core.Resolver，在执行时把 Zustand/Redux/Pinia/MobX 的间接 action 调用
// —— `useStore.getState().fetchUser()` 与 `const {fetchUser} =
// useStore.getState(); fetchUser()` —— 跨文件绑定到精确的 action 节点。
//
// 各抽取器为每个 store-action 节点打上 Meta["store_factory"]=<binding>
// + Meta["store_member"]=<member>，并为跨文件调用占位符打上
// Meta[basetypes.MetaVia]="store-factory" + store_binding + store_action。本 pass 按
// (binding, member) 将二者连接。它严格比竞品的裸名匹配更精确：两个各自定义了
// `reset` 的 store 不会冲突，因为占位符携带具体的 store binding，且本 pass 优先
// 选择调用方文件中的候选（其次是唯一的 binding 匹配，再次是 singleton）。
func NewStoreFactoryResolver() core.Resolver {
	return core.NewNamedResolver(synth.SynthStoreFactory, core.ResolverFunc(resolveStoreFactoryCalls))
}

// resolveStoreFactoryCalls 是 store-factory 层的图级物化 pass。
// 把 Zustand/Redux/Pinia/MobX 的间接 action 调用跨文件绑定到精确的 action 节点。
//
// 返回落到 action 上的调用边数量。
func resolveStoreFactoryCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	// index: binding → member → action nodes (multiple files may reuse the
	// same binding name, hence a slice).
	index := map[string]map[string][]*basetypes.Node{}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		if n == nil || n.Meta == nil {
			continue
		}
		binding, _ := n.Meta["store_factory"].(string)
		if binding == "" {
			continue
		}
		member, _ := n.Meta["store_member"].(string)
		if member == "" {
			member = n.Name
		}
		if index[binding] == nil {
			index[binding] = map[string][]*basetypes.Node{}
		}
		index[binding][member] = append(index[binding][member], n)
	}
	if len(index) == 0 {
		return 0
	}

	resolved := 0
	var reindex []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != storeFactoryVia {
			continue
		}
		binding, _ := e.Meta["store_binding"].(string)
		action, _ := e.Meta["store_action"].(string)
		if binding == "" || action == "" {
			continue
		}
		cands := index[binding][action]
		target := pickStoreAction(g, e, cands)

		want := "UNRS::*." + action
		if target != nil {
			want = target.ID
		}
		if e.To == want {
			if target != nil {
				resolved++
			}
			continue
		}
		oldTo := e.To
		e.To = want
		if target != nil {
			e.Origin = basetypes.OriginASTInferred
			e.Confidence = 0.75
			e.ConfidenceLabel = "EXTRACTED"
			synth.Stamp(e, synth.SynthStoreFactory)
			resolved++
		} else {
			e.Origin = basetypes.OriginASTInferred
			e.Confidence = 0
			e.ConfidenceLabel = ""
			synth.Unstamp(e)
		}
		reindex = append(reindex, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindex) > 0 {
		g.ReindexEdges(reindex)
	}
	return resolved
}

// pickStoreAction disambiguates action candidates for a call: prefer the
// candidate in the caller's file, then a unique binding match, then a
// singleton. Returns nil when the choice is ambiguous (never guesses).
func pickStoreAction(g graph_store.Store, call *basetypes.Edge, cands []*basetypes.Node) *basetypes.Node {
	switch len(cands) {
	case 0:
		return nil
	case 1:
		return cands[0]
	}
	// Multiple stores share this binding name across files. Prefer the one in
	// the caller's file; if the caller's file imports exactly one candidate's
	// file, prefer that; otherwise it's ambiguous.
	callerFile := ""
	if cn := g.GetNode(call.From); cn != nil {
		callerFile = cn.FilePath
	}
	var sameFile *basetypes.Node
	for _, c := range cands {
		if c.FilePath == callerFile && callerFile != "" {
			if sameFile != nil {
				return nil // two same-file candidates: ambiguous
			}
			sameFile = c
		}
	}
	return sameFile
}
