// Package passes 提供 resolver2 的后处理 pass 插件。
//
// speculative.go 为带标签的盲点调用形态铸造推测性调用边。
// 禁用时为空操作。
package passes

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// Speculative dynamic-dispatch synthesis. Some call shapes are genuine static
// blind spots that no precision-first framework rule covers: computed member
// calls `obj["foo"]()`, getattr-style dispatch `getattr(o, "foo")()`, and
// decorator registries. The extractor stamps these dropped calls with
// Meta["dyn_shape"] + Meta["dyn_key"] (the method name when it is a literal),
// and this opt-in pass mints LOW-confidence best-guess `calls` edges to the
// plausible same-name targets — tagged OriginSpeculative + Meta[speculative]
// so they are hidden from every default query and surfaced only on demand.

const (
	// speculativeFanoutCap: above this many candidates the confidence floors;
	// above the hard cap the whole set is dropped as noise.
	speculativeFanoutCap = 12
	speculativeHardCap   = 40

	// synthSpeculative is the stable provenance tag for speculative edges.
	synthSpeculative = "speculative-dispatch"
	// metaSynthesizedBy records the synthesizer name on the edge.
	metaSynthesizedBy = "synthesized_by"
	// metaProvenance marks the edge as heuristic-derived.
	metaProvenance = "provenance"
	// provenanceHeuristic is the fixed value written to metaProvenance.
	provenanceHeuristic = "heuristic"
)

// ResolveSpeculativeDispatch mints speculative call edges for tagged blind-spot
// call shapes. Returns the number of edges created.
func ResolveSpeculativeDispatch(g graph_store.Store, enabled bool) int {
	if g == nil || !enabled {
		return 0
	}

	// Existing resolved call pairs, so a speculative edge never duplicates a
	// real one from the same caller to the same target.
	existing := map[string]bool{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.IsSpeculative() {
			continue
		}
		if !repoutils.IsUnresolvedTarget(e.To) {
			existing[e.From+"\x00"+e.To] = true
		}
	}

	type spec struct {
		from, to, file, shape, key string
		line, n                    int
	}
	var specs []spec
	seen := map[string]bool{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		shape, _ := e.Meta["dyn_shape"].(string)
		if shape == "" {
			continue
		}
		key, _ := e.Meta["dyn_key"].(string)
		if key == "" {
			continue // v1: literal-key shapes only (variable-key is unbounded)
		}
		callerLang := ""
		if c := g.GetNode(e.From); c != nil {
			callerLang = c.Language
		}
		cands := speculativeCandidates(g, key, callerLang)
		if len(cands) == 0 || len(cands) > speculativeHardCap {
			continue
		}
		for _, c := range cands {
			if existing[e.From+"\x00"+c.ID] {
				continue
			}
			k := e.From + "\x00" + c.ID
			if seen[k] {
				continue
			}
			seen[k] = true
			specs = append(specs, spec{from: e.From, to: c.ID, file: e.SourceFile, line: e.Line, shape: shape, key: key, n: len(cands)})
		}
	}

	resolved := 0
	for _, s := range specs {
		conf := 1.0 / float64(s.n)
		if s.n > speculativeFanoutCap {
			conf = 0.05
		}
		if conf > 0.45 {
			conf = 0.45
		}
		if conf < 0.05 {
			conf = 0.05
		}
		g.AddEdge(&basetypes.Edge{
			From: s.from, To: s.to, Kind: basetypes.EdgeCalls,
			SourceFile: s.file, Line: s.line,
			Origin:          basetypes.OriginSpeculative,
			Confidence:      conf,
			ConfidenceLabel: "",
			Meta: map[string]any{
				basetypes.MetaSpeculative: true,
				metaSynthesizedBy:         synthSpeculative,
				metaProvenance:            provenanceHeuristic,
				basetypes.MetaVia:         "speculative." + s.shape,
				"candidate_count":         s.n,
				"dyn_key":                 s.key,
			},
		})
		resolved++
	}
	return resolved
}

// speculativeCandidates returns the plausible targets for a literal dispatch
// key: function/method definitions of that exact name, in the caller's
// language family, excluding stubs.
func speculativeCandidates(g graph_store.Store, key, callerLang string) []*basetypes.Node {
	var out []*basetypes.Node
	for _, n := range g.FindNodesByName(key) {
		if n == nil {
			continue
		}
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			continue
		}
		if basetypes.IsExternalSource(n.ID) || repoutils.IsUnresolvedTarget(n.ID) {
			continue
		}
		if callerLang != "" && n.Language != "" && n.Language != callerLang {
			continue
		}
		out = append(out, n)
	}
	return out
}
