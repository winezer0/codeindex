package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// buildTemporalIndex (a) stamps temporal_role on every node identifiable
// as a Temporal workflow / activity via either Go `worker.Register*`
// calls or Java `@ActivityInterface` / `@WorkflowInterface` annotations
// (propagated to interface implementors), and (b) returns a name index
// the stub-call resolver consults.
//
// registerEdges and annotatedEdges are the temporal.register EdgeCalls
// edges and the temporal-annotation EdgeAnnotated edges, already
// collected by the single ResolveTemporalCalls sweep — passing them in
// avoids re-scanning the (largest) EdgeCalls class and the EdgeAnnotated
// class a second time.
func buildTemporalIndex(g graph_store.Store, registerEdges, annotatedEdges []*basetypes.Edge) *temporalIndex {
	idx := &temporalIndex{
		byKindName: map[string][]*basetypes.Node{},
		funcExact:  map[string][]*basetypes.Node{},
		funcByName: map[string][]*basetypes.Node{},
	}

	// funcExact index (Cat 4): every EXPORTED Go function / method by exact
	// bare name, for the signature-gated exact-name last resort. Bounded to
	// exported names carrying a signature so the map stays small; consulted
	// only when register / const-deref / cross-language all abstain.
	indexExactFunc := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" || n.Name == "" {
			return
		}
		if c := n.Name[0]; c < 'A' || c > 'Z' {
			return
		}
		if sig, _ := n.Meta["signature"].(string); sig == "" {
			return
		}
		idx.funcExact[n.Name] = append(idx.funcExact[n.Name], n)
	}

	// Convention index: Go functions / methods named like activities or
	// workflows (suffix "Activity" / "Workflow"), for resolving dispatch
	// to functions the worker-runner registers elsewhere (unregistered
	// here). Bounded to the convention-named set to keep it small. Consumed
	// by lookupConvention as a last-resort fallback after the register- and
	// const-deref-based byKindName lookups miss.
	indexConventionFunc := func(n *basetypes.Node) {
		if n == nil || n.Language != "go" {
			return
		}
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			return
		}
		if strings.HasSuffix(n.Name, "Activity") || strings.HasSuffix(n.Name, "Workflow") {
			idx.funcByName[n.Name] = append(idx.funcByName[n.Name], n)
		}
	}

	// Single sweep over functions + methods populates both indexes.
	indexFuncNode := func(n *basetypes.Node) {
		indexExactFunc(n)
		indexConventionFunc(n)
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		indexFuncNode(n)
	}
	for n := range g.NodesByKind(basetypes.KindMethod) {
		indexFuncNode(n)
	}

	// Phase 1 — Go side. Walk the pre-collected `temporal.register` edges
	// and stamp the registered function's node.
	//
	// Collect every register edge's targets first so we can batch-fetch
	// every caller node and resolve every Go target name in one pair of
	// round-trips, instead of N AllNodes scans + N GetNode calls.
	type goRegister struct {
		edge *basetypes.Edge
		kind string
		// name is the function-reference identifier (used to locate the
		// registered node); regName is the canonical registered name (the
		// index key) — they differ only when RegisterActivityWithOptions
		// overrides the name via RegisterOptions{Name: "..."}. For a plural
		// registration name is the struct TYPE name and regName is unused.
		name, regName string
		// plural marks a RegisterActivities(&Struct{}) struct registration:
		// every exported method of the struct is promoted to an activity.
		plural bool
	}
	var goRegisters []goRegister
	registerCallerIDs := map[string]struct{}{}
	registerNames := map[string]struct{}{}
	for _, e := range registerEdges {
		if e == nil || e.Meta == nil {
			continue
		}
		kind, _ := e.Meta[basetypes.MetaTemporalKind].(string)
		name, _ := e.Meta[basetypes.MetaTemporalName].(string)
		if kind == "" || name == "" {
			continue
		}
		regName, _ := e.Meta["temporal_registered_name"].(string)
		if regName == "" {
			regName = name
		}
		plural, _ := e.Meta["temporal_register_plural"].(bool)
		goRegisters = append(goRegisters, goRegister{edge: e, kind: kind, name: name, regName: regName, plural: plural})
		if e.From != "" {
			registerCallerIDs[e.From] = struct{}{}
		}
		registerNames[name] = struct{}{}
	}
	callerList := make([]string, 0, len(registerCallerIDs))
	for id := range registerCallerIDs {
		callerList = append(callerList, id)
	}
	registerCallers := g.GetNodesByIDs(callerList)
	nameList := make([]string, 0, len(registerNames))
	for n := range registerNames {
		nameList = append(nameList, n)
	}
	candidatesByName := g.FindNodesByNames(nameList)

	for _, r := range goRegisters {
		caller := registerCallers[r.edge.From]
		if caller == nil {
			continue
		}
		if r.plural {
			// RegisterActivities(&MyActivities{}): promote every exported
			// method of the struct to an activity keyed by its method name.
			typeNode := pickGoTypeNode(candidatesByName[r.name], caller)
			if typeNode == nil {
				continue
			}
			for _, m := range exportedGoMethodsOfType(g, typeNode) {
				stampTemporalRole(g, m, r.kind, m.Name)
				idx.byKindName[r.kind+"::"+m.Name] = append(idx.byKindName[r.kind+"::"+m.Name], m)
			}
			continue
		}
		target := pickGoTemporalTarget(candidatesByName[r.name], caller)
		if target == nil {
			continue
		}
		// Stamp + index under the canonical registered name (regName),
		// which is the func-ref name unless a RegisterOptions{Name}
		// override renamed it — that is the name a dispatch matches.
		stampTemporalRole(g, target, r.kind, r.regName)
		idx.byKindName[r.kind+"::"+r.regName] = append(idx.byKindName[r.kind+"::"+r.regName], target)
	}

	// Phase 2 — Java side. Walk the pre-collected temporal-annotation
	// `EdgeAnnotated` edges to find temporal-tagged interfaces and
	// methods. As with Phase 1, batch the From-side GetNode calls.
	type javaAnno struct {
		fromID                string
		ifaceRole, methodRole string
		args                  string // raw annotation inner-parens text
	}
	var javaAnnos []javaAnno
	annoFromIDs := map[string]struct{}{}
	for _, e := range annotatedEdges {
		if e == nil {
			continue
		}
		role, methodRole := temporalRoleForJavaAnnotation(e.To)
		if role == "" && methodRole == "" {
			continue
		}
		args, _ := e.Meta["args"].(string)
		javaAnnos = append(javaAnnos, javaAnno{fromID: e.From, ifaceRole: role, methodRole: methodRole, args: args})
		if e.From != "" {
			annoFromIDs[e.From] = struct{}{}
		}
	}
	annoFromList := make([]string, 0, len(annoFromIDs))
	for id := range annoFromIDs {
		annoFromList = append(annoFromList, id)
	}
	annoFromNodes := g.GetNodesByIDs(annoFromList)

	type javaIfaceTag struct {
		ifaceID    string
		role       string // "activity_interface" / "workflow_interface"
		namePrefix string // @ActivityInterface(namePrefix = "...")
	}
	var javaIfaces []javaIfaceTag
	for _, a := range javaAnnos {
		from := annoFromNodes[a.fromID]
		if from == nil {
			continue
		}
		// Method-level annotation: stamp + index under the canonical
		// Temporal name (explicit @XxxMethod(name=) > activity Capitalize >
		// bare method name) so it keys off the same string a matching Go
		// registration uses.
		if a.methodRole != "" && (from.Kind == basetypes.KindMethod || from.Kind == basetypes.KindFunction) {
			canonical := javaMethodCanonicalName(a.methodRole, from.Name, a.args)
			stampTemporalRole(g, from, a.methodRole, canonical)
			key := normaliseTemporalKind(a.methodRole) + "::" + canonical
			idx.byKindName[key] = append(idx.byKindName[key], from)
			continue
		}
		// Interface-level annotation: queue for the propagation pass.
		if a.ifaceRole != "" && from.Kind == basetypes.KindInterface {
			stampTemporalRole(g, from, a.ifaceRole, from.Name)
			javaIfaces = append(javaIfaces, javaIfaceTag{
				ifaceID:    from.ID,
				role:       a.ifaceRole,
				namePrefix: javaAnnotationStringArg(a.args, "namePrefix"),
			})
		}
	}

	// Phase 3 — Java propagation. For each tagged interface, find its
	// methods (flat nodes living in the same file, within the
	// interface's line range) and stamp them. Then walk EdgeImplements
	// from each implementor and tag its same-named methods.
	//
	// Build a single Java method index up front via NodesByKind, then
	// project it into the two views the propagation needs:
	//   - methodsByFile: file path → []*method (used for interface
	//     methods, which the Java extractor emits as flat
	//     <file>::<name> nodes whose StartLine sits inside the
	//     interface's line range).
	//   - methodsByReceiver: receiver class name → []*method (used for
	//     impl-class methods, which carry Meta[basetypes.MetaReceiver]).
	// One pass beats AllNodes() per interface.
	javaMethodsByFile, javaMethodsByReceiver := buildJavaMethodViews(g, len(javaIfaces))

	// Prefetch the interface nodes + the implementing-type nodes for
	// the entire iface set so the propagation loop never issues an
	// inline GetNode.
	ifaceIDs := make([]string, 0, len(javaIfaces))
	for _, t := range javaIfaces {
		ifaceIDs = append(ifaceIDs, t.ifaceID)
	}
	ifaceNodes := g.GetNodesByIDs(ifaceIDs)
	implTypeIDSet := map[string]struct{}{}
	implIDsByIface := map[string][]string{}
	for _, t := range javaIfaces {
		for _, ie := range g.GetInEdges(t.ifaceID) {
			if ie == nil || ie.Kind != basetypes.EdgeImplements {
				continue
			}
			implIDsByIface[t.ifaceID] = append(implIDsByIface[t.ifaceID], ie.From)
			if ie.From != "" {
				implTypeIDSet[ie.From] = struct{}{}
			}
		}
	}
	implTypeIDList := make([]string, 0, len(implTypeIDSet))
	for id := range implTypeIDSet {
		implTypeIDList = append(implTypeIDList, id)
	}
	implTypeNodes := g.GetNodesByIDs(implTypeIDList)

	for _, t := range javaIfaces {
		methodRole := "activity"
		if t.role == "workflow_interface" {
			methodRole = "workflow"
		}
		iface := ifaceNodes[t.ifaceID]
		if iface == nil {
			continue
		}
		// Canonical Temporal name for a method of this interface: a
		// workflow's type is the interface simple name; an activity's type
		// is its method name capitalized, with the @ActivityInterface
		// namePrefix prepended. Keyed the same for interface and impl
		// methods (same method name) so a dispatch lands on either.
		canonicalFor := func(m *basetypes.Node) string {
			if t.role == "workflow_interface" {
				return iface.Name
			}
			return t.namePrefix + capitalizeASCII(m.Name)
		}
		ifaceMethods := collectJavaInterfaceMethodsFromIndex(iface, javaMethodsByFile)
		for _, m := range ifaceMethods {
			// A method carrying its own @WorkflowMethod / @SignalMethod /
			// @QueryMethod / @UpdateMethod annotation was already stamped
			// (with its name= override) in Phase 2 — don't let the
			// interface-level role clobber a more specific method role.
			if r, _ := m.Meta["temporal_role"].(string); r != "" {
				continue
			}
			canonical := canonicalFor(m)
			stampTemporalRole(g, m, methodRole, canonical)
			idx.byKindName[methodRole+"::"+canonical] = append(idx.byKindName[methodRole+"::"+canonical], m)
		}
		// Propagate to implementing classes' methods.
		implMethodNames := map[string]struct{}{}
		for _, m := range ifaceMethods {
			implMethodNames[m.Name] = struct{}{}
		}
		for _, implTypeID := range implIDsByIface[t.ifaceID] {
			implType := implTypeNodes[implTypeID]
			if implType == nil {
				continue
			}
			for _, m := range methodsOfJavaTypeFromIndex(implType, javaMethodsByReceiver) {
				if _, ok := implMethodNames[m.Name]; !ok {
					continue
				}
				canonical := canonicalFor(m)
				stampTemporalRole(g, m, methodRole, canonical)
				idx.byKindName[methodRole+"::"+canonical] = append(idx.byKindName[methodRole+"::"+canonical], m)
			}
		}
	}

	return idx
}
