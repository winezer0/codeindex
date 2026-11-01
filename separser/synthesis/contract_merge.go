package synthesis

import (
	"reflect"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

type contractMergeKey struct {
	id         string
	typ        contractmodel.ContractType
	role       contractmodel.Role
	filePath   string
	line       int
	column     int
	scope      string
	framework  string
	workspace  string
	project    string
	repository string
	symbolID   string
}

// mergeContracts combines parser and fallback facts without collapsing independent consumers.
func mergeContracts(contracts []contractmodel.Contract) []contractmodel.Contract {
	contracts = alignRouteRegistrations(contracts)
	merged := make([]contractmodel.Contract, 0, len(contracts))
	indexes := make(map[contractMergeKey]int, len(contracts))
	conflicts := make(map[int]contractmodel.Contract)
	for _, contract := range contracts {
		key := contractKey(contract)
		if index, ok := indexes[key]; ok {
			prior := merged[index]
			conflict, unresolved := conflicts[index]
			mergeContractFacts(&merged[index], contract)
			if unresolved && !routeFactStronger(contract, conflict) {
				merged[index].SymbolID = ""
			} else if unresolved {
				delete(conflicts, index)
			}
			if prior.SymbolID != "" && contract.SymbolID != "" && merged[index].SymbolID == "" {
				conflicts[index] = prior
			}
			continue
		}
		indexes[key] = len(merged)
		merged = append(merged, contract)
	}
	return merged
}

// contractKey keeps route providers mergeable while preserving independent consumer observations.
func contractKey(contract contractmodel.Contract) contractMergeKey {
	key := contractMergeKey{
		id:         contract.ID,
		typ:        contract.Type,
		role:       contract.Role,
		filePath:   contract.FilePath,
		workspace:  contract.WorkspaceID,
		project:    contract.ProjectID,
		repository: contract.RepoPrefix,
	}
	key.line = contract.Line
	if contract.Role == contractmodel.RoleProvider && isDispatchableRouteType(contract.Type) {
		key.column = contract.Column
		key.scope, _ = contract.Meta[basetypes.MetaRouterScopeID].(string)
		key.framework, _ = contract.Meta[basetypes.MetaFramework].(string)
	} else {
		key.symbolID = contract.SymbolID
	}
	return key
}

// mergeContractFacts prefers confirmed symbols and retains metadata from both extractors.
func mergeContractFacts(dst *contractmodel.Contract, src contractmodel.Contract) {
	if dst == nil {
		return
	}
	if dst.Line <= 0 && src.Line > 0 {
		dst.Line = src.Line
	}
	isRouteProvider := isDispatchableRouteType(dst.Type) && dst.Role == contractmodel.RoleProvider
	dstRank, srcRank := routeResolutionRank(*dst), routeResolutionRank(src)
	conflictingRouteSymbols := dst.SymbolID != "" && src.SymbolID != "" && dst.SymbolID != src.SymbolID && isRouteProvider
	if dst.SymbolID == "" && src.SymbolID != "" && (!isRouteProvider || routeFactAtLeastAsStrong(src, *dst)) {
		dst.SymbolID = src.SymbolID
		dst.Origin = src.Origin
	}
	if dst.Meta == nil {
		dst.Meta = make(map[string]any)
	}
	for key, value := range src.Meta {
		if key == basetypes.MetaRouteParticipants || key == basetypes.MetaRouteParticipantState || key == basetypes.MetaRouteParticipantAlternatives {
			continue
		}
		if key == basetypes.MetaRouteHandlers {
			dst.Meta[key] = mergeRouteHandlers(dst.Meta[key], value)
			continue
		}
		if _, exists := dst.Meta[key]; !exists {
			dst.Meta[key] = value
		}
	}
	mergeRouteParticipants(dst.Meta, src.Meta)
	if conflictingRouteSymbols {
		switch {
		case routeFactStronger(src, *dst):
			dst.SymbolID = src.SymbolID
		case !routeFactStronger(*dst, src):
			dst.SymbolID = ""
		}
	}
	if isRouteProvider && srcRank > dstRank {
		for _, key := range []string{basetypes.MetaRouterResolutionState, basetypes.MetaRouterFrameworkProof, basetypes.MetaFramework} {
			if value, ok := src.Meta[key]; ok {
				dst.Meta[key] = value
			}
		}
	}
	if basetypes.OriginScore(contractOrigin(src)) > basetypes.OriginScore(contractOrigin(*dst)) {
		dst.Origin = src.Origin
	}
}

// mergeRouteParticipants retains only matching registration sequences and persists conflicts.
func mergeRouteParticipants(dst, src map[string]any) {
	dstState, _ := dst[basetypes.MetaRouteParticipantState].(string)
	srcState, _ := src[basetypes.MetaRouteParticipantState].(string)
	if dstState == basetypes.RouteParticipantStateConflict || srcState == basetypes.RouteParticipantStateConflict {
		preserveParticipantAlternatives(dst, src)
		delete(dst, basetypes.MetaRouteParticipants)
		dst[basetypes.MetaRouteParticipantState] = basetypes.RouteParticipantStateConflict
		return
	}
	incoming, exists := src[basetypes.MetaRouteParticipants]
	if !exists {
		return
	}
	current, present := dst[basetypes.MetaRouteParticipants]
	decodedIncoming, incomingValid := basetypes.DecodeRouteParticipants(incoming)
	decodedCurrent, currentValid := basetypes.DecodeRouteParticipants(current)
	if !incomingValid || present && (!currentValid || !reflect.DeepEqual(decodedCurrent, decodedIncoming)) {
		preserveParticipantAlternatives(dst, src)
		delete(dst, basetypes.MetaRouteParticipants)
		dst[basetypes.MetaRouteParticipantState] = basetypes.RouteParticipantStateConflict
		return
	}
	dst[basetypes.MetaRouteParticipants] = decodedIncoming
	dst[basetypes.MetaRouteParticipantState] = basetypes.RouteParticipantStatePartial
}

// preserveParticipantAlternatives retains evidence without selecting a conflicting sequence.
func preserveParticipantAlternatives(dst, src map[string]any) {
	var alternatives [][]basetypes.RouteParticipant
	appendSequence := func(sequence []basetypes.RouteParticipant) {
		for _, existing := range alternatives {
			if reflect.DeepEqual(existing, sequence) {
				return
			}
		}
		alternatives = append(alternatives, sequence)
	}
	for _, meta := range []map[string]any{dst, src} {
		for _, sequence := range basetypes.DecodeRouteParticipantAlternatives(meta[basetypes.MetaRouteParticipantAlternatives]) {
			appendSequence(sequence)
		}
		if sequence, valid := basetypes.DecodeRouteParticipants(meta[basetypes.MetaRouteParticipants]); valid {
			appendSequence(sequence)
		}
	}
	if len(alternatives) != 0 {
		dst[basetypes.MetaRouteParticipantAlternatives] = alternatives
	}
}

// routeFactStronger compares route facts by resolution state and then evidence origin.
func routeFactStronger(src, dst contractmodel.Contract) bool {
	srcRank, dstRank := routeResolutionRank(src), routeResolutionRank(dst)
	if srcRank != dstRank {
		return srcRank > dstRank
	}
	return basetypes.OriginScore(contractOrigin(src)) > basetypes.OriginScore(contractOrigin(dst))
}

// routeFactAtLeastAsStrong reports whether src can fill a missing route binding.
func routeFactAtLeastAsStrong(src, dst contractmodel.Contract) bool {
	return routeFactStronger(src, dst) || (!routeFactStronger(dst, src) && contractOrigin(src) == contractOrigin(dst))
}

// routeResolutionRank orders parser-confirmed facts above unclassified fallback facts.
func routeResolutionRank(contract contractmodel.Contract) int {
	if contract.Meta == nil {
		return 1
	}
	state, _ := contract.Meta[basetypes.MetaRouterResolutionState].(string)
	switch state {
	case basetypes.RouterResolutionDynamic:
		return 0
	case basetypes.RouterResolutionCandidate:
		return 1
	case basetypes.RouterResolutionResolved:
		return 2
	default:
		return 1
	}
}

// hasRouteHandlers reports whether merged route metadata contains candidates for rebinding.
func hasRouteHandlers(meta map[string]any) bool {
	handlers, _ := meta[basetypes.MetaRouteHandlers].([]string)
	return len(handlers) > 0
}

// mergeRouteHandlers unions route handler candidates while preserving discovery order.
func mergeRouteHandlers(existing, incoming any) []string {
	seen := make(map[string]struct{})
	merged := make([]string, 0)
	appendValues := func(value any) {
		values, ok := value.([]string)
		if !ok {
			return
		}
		for _, item := range values {
			if item == "" {
				continue
			}
			if _, exists := seen[item]; exists {
				continue
			}
			seen[item] = struct{}{}
			merged = append(merged, item)
		}
	}
	appendValues(existing)
	appendValues(incoming)
	return merged
}
