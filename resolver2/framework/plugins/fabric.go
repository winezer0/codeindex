package plugins

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// fabricBridgeVia marks a synthesized Fabric spec↔native-view-manager edge.
const fabricBridgeVia = "fabric.component"

// FabricComponents is the core.Resolver for Fabric / Codegen view-component
// framework-dispatch synthesis.
//
// TS extractors emit a node for each codegenNativeComponent<Props>('Name') spec
// (Meta kind_type with fabric_component, plus fabric_events from
// DirectEventHandler props); ObjC and Java extractors emit a node for each
// native view manager (kind_type with fabric_component derived from the manager
// class name, plus fabric_props). This pass binds specs to their native
// implementations by component name, using bidirectional EdgeReferences
// bridge edges so that Fabric component specs resolve to the native code that
// renders them.
//
// Fully recomputed and idempotent: graph.AddEdge deduplicates by key,
// graph.EvictFile drops the bridge in both directions when either endpoint file
// is re-indexed. Edges run at ast_inferred confidence and carry full synthesizer
// provenance.
//
// Run returns the number of Fabric specs bound to at least one native view
// manager.
var FabricComponents core.Resolver = core.NewNamedResolver(
	synth.SynthFabric,
	core.ResolverFunc(resolveFabricComponents),
)

// resolveFabricComponents runs the Fabric component bridge synthesis pass over g.
func resolveFabricComponents(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	var specs []*basetypes.Node
	nativeByComponent := map[string][]*basetypes.Node{}
	for _, n := range nodesByKindsOrAll(g, basetypes.KindType) {
		if n == nil || n.Meta == nil {
			continue
		}
		comp, _ := n.Meta["fabric_component"].(string)
		if comp == "" {
			continue
		}
		if _, isNative := n.Meta["fabric_native"]; isNative {
			nativeByComponent[fabricNormalize(comp)] = append(nativeByComponent[fabricNormalize(comp)], n)
		} else {
			specs = append(specs, n)
		}
	}
	if len(specs) == 0 || len(nativeByComponent) == 0 {
		return 0
	}

	var batch []*basetypes.Edge
	bound := 0
	for _, spec := range specs {
		comp, _ := spec.Meta["fabric_component"].(string)
		matches := nativeByComponent[fabricNormalize(comp)]
		if len(matches) == 0 {
			continue
		}
		linked := false
		for _, native := range matches {
			if native.ID == spec.ID {
				continue
			}
			batch = append(batch,
				fabricBridgeEdge(spec, native, comp),
				fabricBridgeEdge(native, spec, comp),
			)
			linked = true
		}
		if linked {
			bound++
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return bound
}

// fabricNormalize folds a component name for cross-language matching: the
// native side often carries platform prefixes/suffixes the JS spec drops
// (RCTWebView ↔ WebView). Lower-cases and strips a leading "rct"/"rn".
func fabricNormalize(name string) string {
	n := strings.ToLower(name)
	n = strings.TrimPrefix(n, "rct")
	n = strings.TrimPrefix(n, "rn")
	return n
}

func fabricBridgeEdge(from, to *basetypes.Node, component string) *basetypes.Edge {
	return &basetypes.Edge{
		From:            from.ID,
		To:              to.ID,
		Kind:            basetypes.EdgeReferences,
		SourceFile:      from.FilePath,
		Line:            from.StartLine,
		Confidence:      0.6,
		ConfidenceLabel: "",
		Origin:          basetypes.OriginASTInferred,
		Meta: map[string]any{
			basetypes.MetaVia:        fabricBridgeVia,
			"fabric_component":       component,
			"to_language":            to.Language,
			synth.MetaSynthesizedBy:  synth.SynthFabric,
			synth.MetaProvenance:     synth.ProvenanceHeuristic,
		},
	}
}
