package plugins

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// expoBridgeVia marks a synthesized JS→Expo-native call edge.
const expoBridgeVia = "expo.bridge"

// ExpoModuleBridge is the core.Resolver for Expo Modules framework-dispatch synthesis.
//
// Swift/Kotlin extractors stamp synthesized method nodes decoded from the Expo DSL
// (Name / Function / AsyncFunction) with expo_module + expo_method markers. JS/TS
// extractors already emit an rn.native placeholder call edge
// (Meta[basetypes.MetaVia]="rn.native", rn_module + rn_method) for the canonical
// requireNativeModule('Foo').bar() Expo JS consumption form. This pass connects the two:
// for every such JS call it synthesizes a calls edge to each Expo native implementation
// of that (module, method).
//
// Fully recomputed and idempotent: graph.AddEdge deduplicates by key, graph.EvictFile
// drops the edge in both directions when either endpoint file is re-indexed. Edges run
// at ast_inferred confidence and carry full synthesizer provenance.
//
// Run returns the number of Expo bridge edges synthesized.
var ExpoModuleBridge core.Resolver = core.NewNamedResolver(
	synth.SynthExpoModules,
	core.ResolverFunc(resolveExpoModuleBridge),
)

// resolveExpoModuleBridge runs the Expo Modules bridge synthesis pass over g.
func resolveExpoModuleBridge(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	type modKey struct{ module, method string }
	expoByKey := map[modKey][]*basetypes.Node{}
	for _, n := range nodesByKindsOrAll(g, basetypes.KindMethod) {
		if n == nil || n.Meta == nil {
			continue
		}
		mod, _ := n.Meta["expo_module"].(string)
		meth, _ := n.Meta["expo_method"].(string)
		if mod == "" || meth == "" {
			continue
		}
		expoByKey[modKey{mod, meth}] = append(expoByKey[modKey{mod, meth}], n)
	}
	if len(expoByKey) == 0 {
		return 0
	}

	type pairKey struct{ from, to string }
	seenPair := map[pairKey]bool{}
	var batch []*basetypes.Edge
	synthesized := 0
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaRNNative {
			continue
		}
		mod, _ := e.Meta[basetypes.MetaRNModule].(string)
		meth, _ := e.Meta[basetypes.MetaRNMethod].(string)
		if mod == "" || meth == "" {
			continue
		}
		for _, native := range expoByKey[modKey{mod, meth}] {
			if native.ID == "" || native.ID == e.From {
				continue
			}
			pk := pairKey{from: e.From, to: native.ID}
			if seenPair[pk] {
				continue
			}
			seenPair[pk] = true
			edge := &basetypes.Edge{
				From:            e.From,
				To:              native.ID,
				Kind:            basetypes.EdgeCalls,
				SourceFile:      e.SourceFile,
				Line:            e.Line,
				Confidence:      0.6,
				ConfidenceLabel: "",
				Origin:          basetypes.OriginASTInferred,
				Meta: map[string]any{
					basetypes.MetaVia:        expoBridgeVia,
					"expo_module":            mod,
					"expo_method":            meth,
					basetypes.MetaNativeLang: native.Language,
					synth.MetaSynthesizedBy:  synth.SynthExpoModules,
					synth.MetaProvenance:     synth.ProvenanceHeuristic,
				},
			}
			batch = append(batch, edge)
			synthesized++
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return synthesized
}
