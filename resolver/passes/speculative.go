package passes

import (
	"context"
	"reflect"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const maxDynamicCandidates = 40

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
		fact := basetypes.DynamicCallFactFromEdge(edge)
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
	target := basetypes.ParseUnifiedNodeID(edge.To)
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
	runtimeCandidates := dynamicResolutionCandidates(edge, candidates, mechanism)
	ids := make([]string, 0, len(runtimeCandidates))
	seen := make(map[string]struct{}, len(runtimeCandidates))
	evidence := make([]basetypes.CandidateEvidence, 0, len(runtimeCandidates))
	for _, candidate := range runtimeCandidates {
		if candidate.Target == "" {
			continue
		}
		if _, exists := seen[candidate.Target]; exists {
			continue
		}
		seen[candidate.Target] = struct{}{}
		ids = append(ids, candidate.Target)
		evidence = append(evidence, basetypes.CandidateEvidence{
			CandidateID: candidate.Target, MatchType: "dynamic_dispatch", Reason: candidate.Reason,
		})
	}
	sort.Strings(ids)
	sort.SliceStable(evidence, func(i, j int) bool { return evidence[i].CandidateID < evidence[j].CandidateID })
	edge.Meta[basetypes.MetaCandidateCount] = len(ids)
	edge.Meta[basetypes.MetaCandidateIDs] = ids
	edge.Meta[basetypes.MetaCandidateSource] = mechanism
	edge.Meta[basetypes.MetaCandidateEvidence] = evidence
	edge.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonSpeculativeDispatch
	edge.Meta[basetypes.MetaSpeculative] = true
	edge.Origin = basetypes.OriginSpeculative
	return !reflect.DeepEqual(before, dynamicEvidenceStateOf(edge))
}

func dynamicResolutionCandidates(edge *basetypes.Edge, candidates []*basetypes.Node, mechanism string) []basetypes.ResolutionCandidate {
	result := make([]basetypes.ResolutionCandidate, 0, len(candidates))
	receiver := dynamicReceiverType(edge)
	for rank, candidate := range candidates {
		if candidate == nil || candidate.ID == "" {
			continue
		}
		reason := mechanism
		if receiver != "" && typeName(candidate) == receiver {
			reason = "receiver_type"
		}
		result = append(result, basetypes.ResolutionCandidate{
			Target:   candidate.ID,
			Evidence: []basetypes.TypeEvidence{{Name: typeName(candidate), Level: basetypes.TypeEvidenceInferred, Source: reason, ScopeID: candidate.ScopeID, Language: candidate.Language}},
			Origin:   basetypes.OriginSpeculative, Rank: rank, Reason: reason,
		})
	}
	return result
}

func markDynamicBoundary(edge *basetypes.Edge, mechanism string) bool {
	if edge == nil {
		return false
	}
	before := dynamicEvidenceStateOf(edge)
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	delete(edge.Meta, basetypes.MetaCandidateIDs)
	delete(edge.Meta, basetypes.MetaCandidateEvidence)
	edge.Meta[basetypes.MetaCandidateCount] = 0
	edge.Meta[basetypes.MetaCandidateSource] = mechanism
	edge.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonSpeculativeDispatch
	edge.Meta[basetypes.MetaSpeculative] = true
	edge.Origin = basetypes.OriginSpeculative
	return !reflect.DeepEqual(before, dynamicEvidenceStateOf(edge))
}

func markDynamicTruncated(edge *basetypes.Edge, mechanism string, count int) bool {
	if edge == nil {
		return false
	}
	before := dynamicEvidenceStateOf(edge)
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	delete(edge.Meta, basetypes.MetaCandidateIDs)
	delete(edge.Meta, basetypes.MetaCandidateEvidence)
	edge.Meta[basetypes.MetaCandidateCount] = count
	edge.Meta[basetypes.MetaCandidateSource] = mechanism
	edge.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonSpeculativeDispatch
	edge.Meta[basetypes.MetaSpeculative] = true
	edge.Origin = basetypes.OriginSpeculative
	return !reflect.DeepEqual(before, dynamicEvidenceStateOf(edge))
}

type dynamicEvidenceState struct {
	Count       int
	Source      string
	Reason      string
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
	state.Speculative, _ = edge.Meta[basetypes.MetaSpeculative].(bool)
	if count, ok := edge.Meta[basetypes.MetaCandidateCount].(int); ok {
		state.Count = count
	} else if count, ok := edge.Meta[basetypes.MetaCandidateCount].(float64); ok {
		state.Count = int(count)
	}
	state.IDs = append([]string(nil), candidateIDsFromMeta(edge.Meta[basetypes.MetaCandidateIDs])...)
	state.Evidence = append([]basetypes.CandidateEvidence(nil), candidateEvidenceFromMeta(edge.Meta[basetypes.MetaCandidateEvidence])...)
	return state
}

func candidateIDsFromMeta(value any) []string {
	switch values := value.(type) {
	case []string:
		return values
	case []any:
		out := make([]string, 0, len(values))
		for _, value := range values {
			if item, ok := value.(string); ok {
				out = append(out, item)
			}
		}
		return out
	default:
		return nil
	}
}

func candidateEvidenceFromMeta(value any) []basetypes.CandidateEvidence {
	switch values := value.(type) {
	case []basetypes.CandidateEvidence:
		return append([]basetypes.CandidateEvidence(nil), values...)
	case []any:
		out := make([]basetypes.CandidateEvidence, 0, len(values))
		for _, item := range values {
			mapped, ok := item.(map[string]any)
			if !ok {
				continue
			}
			evidence := basetypes.CandidateEvidence{}
			evidence.CandidateID, _ = mapped["candidate_id"].(string)
			evidence.MatchType, _ = mapped["match_type"].(string)
			evidence.Reason, _ = mapped["reason"].(string)
			evidence.ImportPath, _ = mapped["import_path"].(string)
			evidence.ImportedName, _ = mapped["imported_name"].(string)
			if evidence.CandidateID != "" {
				out = append(out, evidence)
			}
		}
		return out
	default:
		return nil
	}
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
