package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// resolveTemporalWrapperCalls synthesises temporal.stub edges at callers of
// dispatch wrappers, propagating the caller's literal arg value through the
// wrapper's forwarded parameter.
//
// PURPOSE — synthesize temporal.stub edges at callers of wrapper functions that forward
//
//	a parameter as the dispatch name, propagating the caller's literal arg value
//
// RATIONALE — single-level pass: find edges WITH temporal_name_param, find their callers,
//
//	extract the arg at the wrapper's param position, emit a new stub
//
// KEYWORDS — wrapper-following, temporal.stub, arg_names, single-level
// resolveTemporalWrapperCalls returns the number of fresh wrapper-stub edges
// it synthesised, so the caller can iterate the pass to a fixpoint and follow
// multi-hop (depth>1) wrapper chains.
func resolveTemporalWrapperCalls(g graph_store.Store) int {
	type wrapper struct {
		id, kind, name string
		pos            int
	}
	byID := map[string]wrapper{}
	byName := map[string][]wrapper{}

	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaTemporalStub {
			continue
		}
		param, _ := e.Meta["temporal_name_param"].(string)
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		if param == "" || kind == "" {
			continue
		}
		if _, seen := byID[e.From]; seen {
			continue
		}
		pn := g.GetNode(e.From + "#param:" + param)
		if pn == nil {
			continue
		}
		pos, ok := metaIntValue(pn.Meta["position"])
		if !ok {
			continue
		}
		wname := ""
		if wnode := g.GetNode(e.From); wnode != nil {
			wname = wnode.Name
		}
		w := wrapper{id: e.From, kind: kind, name: wname, pos: pos}
		byID[e.From] = w
		if wname != "" {
			byName[wname] = append(byName[wname], w)
		}
	}
	if len(byID) == 0 {
		return 0
	}

	type pending struct {
		from, file, kind, name, wrapperName string
		line                                int
		// fwdParam, when non-empty, marks this emitted stub as itself a
		// name-forwarding wrapper: the caller passed its OWN parameter
		// (named fwdParam) into the inner wrapper's name position, so the
		// caller is a transitive wrapper the NEXT iteration must discover.
		// The stub then carries temporal_name_param=fwdParam (the depth>1
		// hook), enabling iterative resolution.
		fwdParam string
	}
	var out []pending
	emit := func(w wrapper, ce *basetypes.Edge) {
		if ce.From == w.id {
			return
		}
		name := argNameAt(ce, w.pos)
		if name == "" {
			return
		}
		// Depth>1 propagation: if the forwarded argument is itself a
		// parameter of the caller (a `<caller>#param:<name>` node with a
		// position exists), the caller merely passes a name THROUGH — it is
		// a transitive wrapper. Emit a temporal_name_param stub so the next
		// iteration discovers the caller as a wrapper and reaches its own
		// callers. Otherwise the argument is a literal / const NAME the main
		// resolver lands directly, and no further hop is needed.
		fwd := ""
		if pn := g.GetNode(string(ce.From) + "#param:" + name); pn != nil && pn.Kind == basetypes.KindParam {
			if _, ok := metaIntValue(pn.Meta["position"]); ok {
				fwd = name
			}
		}
		out = append(out, pending{from: ce.From, file: ce.SourceFile, line: ce.Line,
			kind: w.kind, name: name, wrapperName: w.name, fwdParam: fwd})
	}

	for ce := range g.EdgesByKind(basetypes.EdgeCalls) {
		if ce == nil || ce.From == "" || ce.Meta == nil {
			continue
		}
		if _, ok := ce.Meta["arg_names"]; !ok {
			continue
		}
		if w, ok := byID[ce.To]; ok {
			emit(w, ce)
			continue
		}
		callee, _ := ce.Meta["callee"].(string)
		if callee == "" {
			continue
		}
		for _, w := range byName[callee] {
			emit(w, ce)
		}
	}

	added := 0
	for _, p := range out {
		if temporalWrapperStubExists(g, p.from, p.kind, p.name) {
			continue
		}
		meta := map[string]any{
			basetypes.MetaVia:          basetypes.ViaTemporalStub,
			basetypes.MetaTemporalKind: p.kind,
			basetypes.MetaTemporalName: p.name,
			"temporal_via_wrapper":     p.wrapperName,
		}
		// Transitive wrapper: stamp temporal_name_param so the next
		// iteration discovers p.from as a wrapper and propagates through
		// to its own callers (depth > 1).
		if p.fwdParam != "" {
			meta["temporal_name_param"] = p.fwdParam
		}
		g.AddEdge(&basetypes.Edge{
			From: p.from, To: temporalStubPlaceholder(p.kind, p.name),
			Kind: basetypes.EdgeCalls, SourceFile: p.file, Line: p.line,
			Meta: meta,
		})
		added++
	}
	return added
}
