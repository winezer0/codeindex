package externalflow

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

type opaqueOutputIndex struct {
	ports    map[string][]*basetypes.Node
	reads    map[outputSite][]*basetypes.Node
	markers  map[outputSite][]*basetypes.Node
	allPorts []*basetypes.Node
	methods  []*basetypes.Node
}

// opaqueOutputCalls binds earlier unresolved calls to possible same-scope output, never to verified dispatch.
func (pass *materializer) opaqueOutputCalls(ctx context.Context) error {
	calls, err := graph_store.ReadEdgesByKindStrict(ctx, pass.graph, basetypes.EdgeCalls)
	if err != nil {
		return err
	}
	var allCalls []*basetypes.Edge
	var callerIDs []string
	seen := make(map[string]bool)
	for call := range calls {
		if call == nil {
			continue
		}
		allCalls = append(allCalls, call)
		if !seen[call.From] {
			seen[call.From] = true
			callerIDs = append(callerIDs, call.From)
		}
	}
	callers, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, pass.graph, callerIDs)
	if err != nil {
		return err
	}
	var phpCalls []Invocation
	for _, call := range allCalls {
		if caller := callers[call.From]; caller != nil && caller.Language == basetypes.LanguagePHP {
			phpCalls = append(phpCalls, Invocation{Call: call})
		}
	}
	if len(phpCalls) == 0 {
		return nil
	}
	sort.Slice(phpCalls, func(i, j int) bool {
		return basetypes.StableEdgeSignature(phpCalls[i].Call) < basetypes.StableEdgeSignature(phpCalls[j].Call)
	})
	index, err := pass.indexOpaqueOutputs(ctx)
	if err != nil {
		return err
	}
	// Calls with local bodies can still carry an explicit opaque output port.
	if len(index.allPorts) == 0 {
		return nil
	}
	phpCalls, err = pass.bindCallees(ctx, phpCalls)
	if err != nil {
		return err
	}
	for _, invocation := range phpCalls {
		pass.activeCall = invocation.Call
		if err := pass.bindOpaqueOutputCall(ctx, index, invocation.Call); err != nil {
			if isRecordedBudget(err) {
				continue
			}
			return err
		}
	}
	return nil
}

// indexOpaqueOutputs indexes only explicitly emitted PHP output ports and call snapshots.
func (pass *materializer) indexOpaqueOutputs(ctx context.Context) (opaqueOutputIndex, error) {
	index := opaqueOutputIndex{ports: map[string][]*basetypes.Node{}, reads: map[outputSite][]*basetypes.Node{}, markers: map[outputSite][]*basetypes.Node{}}
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, pass.graph, basetypes.KindLocal)
	if err != nil {
		return index, err
	}
	for node := range nodes {
		if node == nil {
			continue
		}
		owner, _ := node.Meta[basetypes.MetaCallerCallable].(string)
		if owner == "" {
			continue
		}
		if node.Meta[basetypes.MetaPossibleOutputPort] == true {
			index.allPorts = append(index.allPorts, node)
		}
		for _, occurrence := range opaqueOutputOccurrences(node.Meta[basetypes.MetaPossibleOutputCalls]) {
			key := outputSite{owner: owner, occurrence: occurrence}
			if node.Meta[basetypes.MetaPossibleOutputCallMarker] == true {
				index.markers[key] = append(index.markers[key], node)
			} else {
				index.reads[key] = append(index.reads[key], node)
			}
		}
	}
	if err := pass.indexOpaqueOutputOwners(ctx, &index); err != nil {
		return index, err
	}
	for _, ports := range index.ports {
		sort.Slice(ports, func(i, j int) bool { return ports[i].ID < ports[j].ID })
	}
	for _, reads := range index.reads {
		sort.Slice(reads, func(i, j int) bool { return reads[i].ID < reads[j].ID })
	}
	for _, markers := range index.markers {
		sort.Slice(markers, func(i, j int) bool { return markers[i].ID < markers[j].ID })
	}
	sort.Slice(index.allPorts, func(i, j int) bool { return index.allPorts[i].ID < index.allPorts[j].ID })
	sort.Slice(index.methods, func(i, j int) bool { return index.methods[i].ID < index.methods[j].ID })
	return index, nil
}

// indexOpaqueOutputOwners associates ports with their declared callables in one read.
func (pass *materializer) indexOpaqueOutputOwners(ctx context.Context, index *opaqueOutputIndex) error {
	ownerIDs := make([]string, 0, len(index.allPorts))
	for _, port := range index.allPorts {
		owner, _ := port.Meta[basetypes.MetaCallerCallable].(string)
		ownerIDs = append(ownerIDs, owner)
	}
	owners, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, pass.graph, ownerIDs)
	if err != nil {
		return err
	}
	for _, port := range index.allPorts {
		ownerID, _ := port.Meta[basetypes.MetaCallerCallable].(string)
		owner := owners[ownerID]
		if owner == nil {
			continue
		}
		name := opaqueOutputName(owner.Name)
		index.ports[name] = append(index.ports[name], port)
		if owner.Kind == basetypes.KindMethod {
			index.methods = append(index.methods, port)
		}
	}
	return nil
}

// opaqueOutputOccurrences handles the in-memory and JSON-backed metadata representations.
func opaqueOutputOccurrences(raw any) []string {
	switch values := raw.(type) {
	case []string:
		return values
	case []any:
		var result []string
		for _, value := range values {
			if text, ok := value.(string); ok && text != "" {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}

// bindOpaqueOutputCall retains name-compatible ports as candidates at the actual call occurrence.
func (pass *materializer) bindOpaqueOutputCall(ctx context.Context, index opaqueOutputIndex, call *basetypes.Edge) error {
	target := (Invocation{Call: call, Callee: pass.callees[call.To]}).calleeIdentity()
	name := opaqueOutputName(target.Name)
	if name == "" {
		name = opaqueOutputName(target.Method)
	}
	dynamicMethod := !target.IsResolved && target.NodeKind == basetypes.KindMethod &&
		(strings.HasPrefix(target.Name, "$") || strings.HasPrefix(target.Method, "$") ||
			call.Meta[basetypes.MetaDynamicMechanism] == string(basetypes.DynamicMechanismDynamicProperty))
	dynamicFunction := !target.IsResolved && target.NodeKind == basetypes.KindFunction &&
		(strings.HasPrefix(target.Name, "$") || target.Name == "*" &&
			call.Meta[basetypes.MetaDynamicMechanism] == string(basetypes.DynamicMechanismFunctionPointer))
	if (name == "" || name == "*") && !dynamicMethod && !dynamicFunction {
		return nil
	}
	fact := basetypes.DataflowFactFromEdge(call)
	site := outputSite{owner: call.From, occurrence: fact.OccurrenceID}
	reads, markers := index.reads[site], index.markers[site]
	ports := index.ports[name]
	if dynamicFunction {
		ports = index.allPorts
	}
	if dynamicMethod {
		ports = index.methods
	}
	shareReads := len(markers) > 0 && len(ports) > 1 && len(reads) > 1
	var destinations []*basetypes.Node
	for _, marker := range markers {
		if shareReads || marker.Meta[basetypes.MetaPossibleOutputForwarder] == true {
			destinations = append(destinations, marker)
		}
	}
	if !shareReads {
		destinations = append(destinations, reads...)
	}
	for _, port := range ports {
		owner, _ := port.Meta[basetypes.MetaCallerCallable].(string)
		if target.IsResolved && owner != call.To {
			continue
		}
		for _, destination := range destinations {
			if err := pass.addOpaqueOutputCall(ctx, call, port, destination); err != nil {
				return err
			}
		}
	}
	if shareReads {
		for _, marker := range markers {
			for _, read := range reads {
				if err := pass.addOpaqueOutputCall(ctx, call, marker, read); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// opaqueOutputName normalizes only the candidate lookup key, not callable identity.
func opaqueOutputName(name string) string {
	name = strings.ToLower(name)
	if split := strings.LastIndex(name, "\\"); split >= 0 {
		return name[split+1:]
	}
	return name
}

// addOpaqueOutputCall checks scope and budget before emitting an uncertain value edge.
func (pass *materializer) addOpaqueOutputCall(ctx context.Context, call *basetypes.Edge, port, read *basetypes.Node) error {
	valid, err := pass.validValues(ctx, call.From, port.ID, read.ID)
	if err != nil || !valid {
		return err
	}
	if err := pass.admit(call.From); err != nil {
		return err
	}
	edge := graphcopy.CloneEdge(call)
	edge.Kind, edge.From, edge.Origin = basetypes.EdgeValueFlow, port.ID, basetypes.OriginASTInferred
	edge.SetTargetID(read.ID)
	edge.Meta = graphcopy.CloneMeta(edge.Meta)
	if edge.Meta == nil {
		edge.Meta = map[string]any{}
	}
	edge.Meta[basetypes.MetaCandidate], edge.Meta[basetypes.MetaValueProof] = true, basetypes.ValueProofCandidate
	edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueOutput
	return pass.graph.AddEdgeContext(ctx, edge)
}
