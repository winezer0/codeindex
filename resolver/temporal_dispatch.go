package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// resolveTemporalCrossLanguage mints the Java→Go cross-language join for
// Temporal: a Java service / impl method that calls a Temporal workflow,
// signal, or query by name is linked to the registered Go handler of that
// name. The join is name-based and one-way (Java consumers → Go providers)
// because the Go side is where the runtime handler registration lives; the
// reverse direction has no registration to join against.
//
// It is a separate pass from the same-language stub-call resolver: that
// resolver only ever resolves a dispatch to a handler in the SAME language
// (Go→Go, Java→Java), so the cross-language join would never fire there.
// The edges minted here carry Origin=ASTInferred and a `cross_language`
// meta flag, landing them at the speculative tier; they are NOT promoted
// to the high-confidence tier a same-language register match gets.
func resolveTemporalCrossLanguage(g graph_store.Store) {
	// Go provider indexes, by name.
	goWorkflow := map[string][]string{}
	goSignalWf := map[string][]string{}
	goQueryWf := map[string][]string{}
	addGoWorkflow := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" {
			return
		}
		if r, _ := n.Meta["temporal_role"].(string); r != "workflow" {
			return
		}
		name := n.Name
		if tn, _ := n.Meta[basetypes.MetaTemporalName].(string); tn != "" {
			name = tn
		}
		goWorkflow[name] = append(goWorkflow[name], n.ID)
		if n.Name != name {
			goWorkflow[n.Name] = append(goWorkflow[n.Name], n.ID)
		}
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		addGoWorkflow(n)
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		addGoWorkflow(n)
	}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != "temporal.handler" {
			continue
		}
		from := g.GetNode(e.From)
		if from == nil || from.Language != "go" {
			continue
		}
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		if name == "" {
			continue
		}
		switch kind {
		case "signal":
			goSignalWf[name] = append(goSignalWf[name], e.From)
		case "query":
			goQueryWf[name] = append(goQueryWf[name], e.From)
		}
	}
	if len(goWorkflow) == 0 && len(goSignalWf) == 0 && len(goQueryWf) == 0 {
		return
	}

	type link struct {
		from, to, via string
	}
	var out []link
	consume := func(n *basetypes.Node) {
		if n == nil || n.Language != "java" {
			return
		}
		role, _ := n.Meta["temporal_role"].(string)
		name, _ := n.Meta[basetypes.MetaTemporalName].(string)
		if name == "" {
			name = n.Name
		}
		var targets []string
		var via string
		switch role {
		case "workflow":
			targets, via = goWorkflow[name], "temporal.start-workflow"
		case "signal":
			targets, via = goSignalWf[name], "temporal.signal-link"
		case "query":
			targets, via = goQueryWf[name], "temporal.query-link"
		default:
			return
		}
		for _, to := range targets {
			if to != n.ID {
				out = append(out, link{from: n.ID, to: to, via: via})
			}
		}
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		consume(n)
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		consume(n)
	}
	for _, l := range out {
		g.AddEdge(&basetypes.Edge{
			From:   l.from,
			To:     l.to,
			Kind:   basetypes.EdgeCalls,
			Origin: basetypes.OriginASTInferred,
			Meta: map[string]any{
				basetypes.MetaVia: l.via,
				"cross_language":  true,
			},
		})
	}
}

// resolveTemporalExecutorFields rewrites the dispatch name of a method
// stub that reads a receiver field to the string literal the struct was
// constructed with at its (possibly remote) construction site.
//
// PURPOSE — when a struct method reads a field to dispatch an activity/workflow
// (e.g. `workflow.ExecuteActivity(ctx, e.ActivityName)`) and the struct was
// constructed with a string literal for that field
// (`ActivityExecutor{ActivityName: "ChargeCard"}`), this pass rewrites the
// method stub's `temporal_name` from the field name to that literal, so the
// main resolver sweep lands it on the registered handler. The dispatch happens
// IN the method, so the call edge stays anchored to the method (get_callers on
// the activity surfaces the dispatching method, not the construction site).
// RATIONALE — two-edge join: the method-stub edge carries (recvType, field)
// from the dispatch site; the executor-field marker edge carries
// (type, field, value) from the construction site. The join key is
// `recvType::fieldName`. The rewrite is re-derived from the marker edges on
// every pass (never relying on the prior pass's mutation surviving), so it is
// recompute-safe under the full-recompute contract of ResolveTemporalCalls:
// the parser re-emits the stub with `temporal_name=<field>` on reindex, and
// this pass re-applies the literal before the main sweep runs. A
// recvType::field with conflicting construction-site literals is left
// unresolved — same unique-or-nothing policy as the const-deref join.
// KEYWORDS — temporal, executor-field, resolver
func resolveTemporalExecutorFields(g graph_store.Store) {
	// Phase 1: collect the method-stub edges that read a receiver field,
	// grouped by `recvType::field`.
	type dispatch struct {
		stubs []*basetypes.Edge
	}
	byField := map[string]*dispatch{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != basetypes.ViaTemporalStub {
			continue
		}
		field, _ := e.Meta["temporal_name_field"].(string)
		rtype, _ := e.Meta["temporal_recv_type"].(string)
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		if field == "" || rtype == "" || kind == "" {
			continue
		}
		key := rtype + "::" + field
		d := byField[key]
		if d == nil {
			d = &dispatch{}
			byField[key] = d
		}
		d.stubs = append(d.stubs, e)
	}
	if len(byField) == 0 {
		return
	}

	// Phase 2: for each executor-field marker edge, collect the literal
	// construction value per `recvType::field`. A key with conflicting
	// values across construction sites is ambiguous and dropped.
	valByField := map[string]string{}
	ambiguous := map[string]struct{}{}
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil || e.From == "" {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != "temporal.executor-field" {
			continue
		}
		rtype, _ := e.Meta["executor_type"].(string)
		field, _ := e.Meta["executor_field"].(string)
		value, _ := e.Meta["executor_value"].(string)
		if rtype == "" || field == "" || value == "" {
			continue
		}
		key := rtype + "::" + field
		if _, ok := byField[key]; !ok {
			continue
		}
		if existing, seen := valByField[key]; seen && existing != value {
			ambiguous[key] = struct{}{}
			continue
		}
		valByField[key] = value
	}
	for key := range ambiguous {
		delete(valByField, key)
	}

	// Phase 3: rewrite each matched method stub's dispatch name to the
	// construction literal. e.To is left for the main sweep to recompute
	// from the new temporal_name; temporal_name_field / temporal_recv_type
	// are preserved as the join key for the next full-recompute pass.
	for key, value := range valByField {
		d := byField[key]
		if d == nil {
			continue
		}
		for _, e := range d.stubs {
			e.Meta[basetypes.MetaTemporalName] = value
			e.Meta["temporal_via_executor"] = true
		}
	}
}
