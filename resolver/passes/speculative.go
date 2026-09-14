package passes

import (
	"context"
	"reflect"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

const maxDynamicCandidates = basetypes.DefaultPersistedCandidateLimit

// ResolveSpeculativeDispatch annotates dynamic call edges with bounded
// candidate evidence. Candidate branches remain query-time projections.
func ResolveSpeculativeDispatch(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeCalls)
	if err != nil {
		return 0, err
	}
	relations, err := dynamicTypeRelations(ctx, g)
	if err != nil {
		return 0, err
	}
	changed := 0
	for edge := range edges {
		if edge == nil || !isDynamicCall(edge) {
			continue
		}
		fact := dynamicdispatch.FactFromEdge(edge)
		if fact.Mechanism == "" {
			fact.Mechanism = basetypes.DynamicMechanismDynamicProperty
		}
		key := fact.Key
		if fact.KeyKind == basetypes.DynamicKeyConstant {
			key = dynamicConstantValue(ctx, g, edge, key)
		}
		if key == "" || fact.KeyKind == basetypes.DynamicKeyUnknown {
			if markDynamicBoundary(edge, string(fact.Mechanism)) {
				if err := g.PersistEdgeAttributesContext(ctx, edge); err != nil {
					return changed, err
				}
				changed++
			}
			continue
		}
		if dynamicImportIsShadowed(edge) {
			if markDynamicBoundary(edge, string(fact.Mechanism)) {
				if err := g.PersistEdgeAttributesContext(ctx, edge); err != nil {
					return changed, err
				}
				changed++
			}
			continue
		}
		candidates, err := findByName(ctx, g, normalizeCandidateName(key))
		if err != nil {
			return changed, err
		}
		caller, err := graph_store.ReadNodeStrict(ctx, g, edge.From)
		if err != nil {
			return changed, err
		}
		constraint, err := dynamicImportConstraintFor(ctx, g, edge, caller, fact)
		if err != nil {
			return changed, err
		}
		candidates = filterDynamicCandidates(edge, caller, candidates, relations, constraint)
		if len(candidates) > maxDynamicCandidates {
			if markDynamicTruncated(edge, string(fact.Mechanism), len(candidates)) {
				if err := g.PersistEdgeAttributesContext(ctx, edge); err != nil {
					return changed, err
				}
				changed++
			}
			continue
		}
		if annotateDynamicCandidates(edge, candidates, string(fact.Mechanism)) {
			if err := g.PersistEdgeAttributesContext(ctx, edge); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}
func isDynamicCall(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	if value, ok := edge.Meta[basetypes.MetaDynamicMechanism].(string); ok && value != "" {
		return true
	}
	value, _ := edge.Meta[basetypes.MetaDynShape].(string)
	return value != ""
}
func findByName(ctx context.Context, g graph_store.ContextReader, name string) ([]*basetypes.Node, error) {
	nodes, err := graph_store.ReadNodesByNameStrict(ctx, g, name)
	if err != nil {
		return nil, err
	}
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node != nil && node.Name == name && isCallableCandidate(node) {
			out = append(out, node)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

type dynamicImportConstraint struct {
	importPath   string
	importedName string
	direct       bool
}

func filterDynamicCandidates(edge *basetypes.Edge, caller *basetypes.Node, candidates []*basetypes.Node, relations map[string]map[string]struct{}, constraint dynamicImportConstraint) []*basetypes.Node {
	if edge == nil {
		return nil
	}
	target := basetypes.ToNodeFromID(edge.To)
	receiverType := dynamicReceiverType(edge)
	if !constraint.direct && isConcreteImportedName(constraint.importedName) {
		receiverType = constraint.importedName
	}
	hardReceiver := receiverType != "" && dynamicReceiverIsHard(edge)
	out := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || !isCallableCandidate(candidate) {
			continue
		}
		if target.Language != "" && candidate.Language != "" && target.Language != candidate.Language {
			continue
		}
		if constraint.direct && !dynamicCandidateMatchesImport(caller, candidate, constraint.importPath) {
			continue
		}
		if constraint.direct && isConcreteImportedName(constraint.importedName) && candidate.TypeName != "" && simpleDynamicTypeName(candidate.TypeName) != constraint.importedName {
			continue
		}
		if !constraint.direct && target.PkgName != "" && candidate.PkgName != "" && target.PkgName != candidate.PkgName {
			continue
		}
		if caller != nil && caller.ScopeID != "" && candidate.ScopeID != "" && caller.ScopeID != candidate.ScopeID {
			continue
		}
		if hardReceiver && !receiverTypeMatches(candidate, receiverType, relations) {
			continue
		}
		if !dynamicArityMatches(edge, candidate) {
			continue
		}
		out = append(out, candidate)
	}
	return out
}
func annotateDynamicCandidates(edge *basetypes.Edge, candidates []*basetypes.Node, mechanism string) bool {
	if edge == nil {
		return false
	}
	before := dynamicEvidenceStateOf(edge)
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	inputs := make([]resolution.Candidate, 0, len(candidates))
	receiver := dynamicReceiverType(edge)
	for _, candidate := range candidates {
		reason := mechanism
		if receiver != "" && typeName(candidate) == receiver {
			reason = basetypes.CandidateMatchReceiverType
		}
		inputs = append(inputs, resolution.Candidate{Node: candidate, Supports: []basetypes.CandidateSupport{
			resolution.Support(basetypes.CandidateMatchDynamicDispatch, reason, basetypes.OriginSpeculative, basetypes.EvidenceHeuristic, "", ""),
		}})
	}
	decision := resolution.DiscoveryDecision(inputs, resolution.DefaultCandidateLimit, basetypes.EvidenceHeuristic, basetypes.OriginSpeculative, basetypes.ResolverReasonSpeculativeDispatch)
	decision.Source = mechanism
	decision.Apply(edge)
	return !reflect.DeepEqual(before, dynamicEvidenceStateOf(edge))
}
func markDynamicBoundary(edge *basetypes.Edge, mechanism string) bool {
	if edge == nil {
		return false
	}
	before := dynamicEvidenceStateOf(edge)
	decision := resolution.DiscoveryDecision(nil, resolution.DefaultCandidateLimit, basetypes.EvidenceHeuristic, basetypes.OriginSpeculative, basetypes.ResolverReasonSpeculativeDispatch)
	decision.Source = mechanism
	decision.Apply(edge)
	return !reflect.DeepEqual(before, dynamicEvidenceStateOf(edge))
}
func markDynamicTruncated(edge *basetypes.Edge, mechanism string, count int) bool {
	if edge == nil {
		return false
	}
	before := dynamicEvidenceStateOf(edge)
	resolution.TruncatedCandidateDecision(
		count, basetypes.EvidenceHeuristic, basetypes.OriginSpeculative,
		basetypes.ResolverReasonSpeculativeDispatch, mechanism,
	).Apply(edge)
	return !reflect.DeepEqual(before, dynamicEvidenceStateOf(edge))
}

type dynamicEvidenceState struct {
	Count       int
	Source      string
	Reason      string
	Status      string
	Origin      string
	Speculative bool
	IDs         []string
	Evidence    []basetypes.CandidateEvidence
}

func dynamicEvidenceStateOf(edge *basetypes.Edge) dynamicEvidenceState {
	state := dynamicEvidenceState{}
	if edge == nil {
		return state
	}
	state.Origin = edge.Origin
	if edge.Meta == nil {
		return state
	}
	state.Source, _ = edge.Meta[basetypes.MetaCandidateSource].(string)
	state.Reason, _ = edge.Meta[basetypes.MetaResolverReason].(string)
	state.Status, _ = edge.Meta[basetypes.MetaCandidateStatus].(string)
	state.Speculative = edge.Origin == basetypes.OriginSpeculative
	if count, ok := edge.Meta[basetypes.MetaCandidateCount].(int); ok {
		state.Count = count
	} else if count, ok := edge.Meta[basetypes.MetaCandidateCount].(float64); ok {
		state.Count = int(count)
	}
	state.Evidence = append([]basetypes.CandidateEvidence(nil), candidateEvidenceFromMeta(edge.Meta[basetypes.MetaCandidateEvidence])...)
	for _, candidate := range state.Evidence {
		state.IDs = append(state.IDs, candidate.CandidateID)
	}
	return state
}
func candidateEvidenceFromMeta(value any) []basetypes.CandidateEvidence {
	values, err := basetypes.DecodeCandidateEvidence(value)
	if err != nil {
		return nil
	}
	return values
}
func normalizeCandidateName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) >= 2 && ((name[0] == '"' && name[len(name)-1] == '"') || (name[0] == '\'' && name[len(name)-1] == '\'')) {
		return name[1 : len(name)-1]
	}
	return name
}
func isCallableCandidate(node *basetypes.Node) bool {
	return node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod)
}
func dynamicReceiverType(edge *basetypes.Edge) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	return strings.TrimPrefix(strings.TrimSpace(value), "*")
}
func dynamicReceiverIsHard(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	source, _ := edge.Meta[basetypes.MetaReceiverEvidence].(string)
	return source == basetypes.ReceiverEvidenceExplicit || source == basetypes.ReceiverEvidenceTyped
}
func receiverTypeMatches(candidate *basetypes.Node, receiverType string, relations map[string]map[string]struct{}) bool {
	if candidate == nil || candidate.TypeName == "" || receiverType == "" {
		return false
	}
	actual := strings.TrimPrefix(strings.TrimSpace(candidate.TypeName), "*")
	if actual == receiverType {
		return true
	}
	key := dynamicTypeKey(candidate, receiverType)
	_, ok := relations[key][actual]
	return ok
}
func dynamicArityMatches(edge *basetypes.Edge, candidate *basetypes.Node) bool {
	if edge == nil || candidate == nil || edge.ArgCount == nil || candidate.ArgCount == nil {
		return true
	}
	return edge.ArgCount.Intersects(*candidate.ArgCount)
}
