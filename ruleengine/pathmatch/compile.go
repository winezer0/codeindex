package pathmatch

import (
	"errors"
	"sort"
	"strings"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// MaxFlowDepth bounds portable rule traversal independently of an application.
const MaxFlowDepth = 500

// CompilePair translates prepared identity and slots into the canonical public flow contract.
func CompilePair(request PairRequest) (toolscontract.FlowPathRequest, error) {
	options, err := compileOptions(request.Rule, request.Options)
	if err != nil {
		return toolscontract.FlowPathRequest{}, err
	}
	options.SourceReturnIndexes = endpointIndexes(request.Sources, options.SourceReturnIndexes, true)
	options.TargetArgIndexes = endpointIndexes(request.Sinks, options.TargetArgIndexes, false)
	options.TargetOrigins = endpointTargetOrigins(request.Sinks, options.TargetOrigins)
	return toolscontract.FlowPathRequest{FlowQueryOptions: options, SourceIDs: endpointIDs(request.Sources), TargetIDs: endpointIDs(request.Sinks)}, nil
}

// CompileNeighborhood preserves direction and only the known side's slot constraints.
func CompileNeighborhood(request NeighborhoodRequest) (toolscontract.FlowNeighborhoodRequest, error) {
	options, err := compileOptions(request.Rule, request.Options)
	if err != nil {
		return toolscontract.FlowNeighborhoodRequest{}, err
	}
	direction := toolscontract.FlowDirectionReverse
	if request.SourceSide {
		direction = toolscontract.FlowDirectionForward
		options.SourceReturnIndexes = endpointIndexes(request.Endpoints, options.SourceReturnIndexes, true)
	} else {
		options.TargetArgIndexes = endpointIndexes(request.Endpoints, options.TargetArgIndexes, false)
		options.TargetOrigins = endpointTargetOrigins(request.Endpoints, options.TargetOrigins)
	}
	return toolscontract.FlowNeighborhoodRequest{FlowQueryOptions: options, RootIDs: endpointIDs(request.Endpoints), Direction: direction,
		StopAtEntrypoints: !request.SourceSide && request.Rule.GetMode() == rule.ModeCF}, nil
}

// endpointTargetOrigins shares shifted-target policy with the workbench endpoint adapter.
func endpointTargetOrigins(endpoints []Endpoint, configured map[string][]string) map[string][]string {
	values := make([]valueendpoint.Endpoint, 0, len(endpoints))
	for _, endpoint := range endpoints {
		values = append(values, endpoint.Endpoint)
	}
	derived := valueendpoint.TargetOrigins(values)
	result := make(map[string][]string, len(configured)+len(derived))
	for target, origins := range configured {
		result[target] = append([]string(nil), origins...)
	}
	for target, origins := range derived {
		if _, explicit := result[target]; !explicit {
			result[target] = origins
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// compileOptions owns Rule-specific profile, depth and confidence policy without traversing graphs.
func compileOptions(current *rule.Rule, input toolscontract.FlowQueryOptions) (toolscontract.FlowQueryOptions, error) {
	if current == nil {
		return toolscontract.FlowQueryOptions{}, errors.New(ruleRequired)
	}
	options := input
	switch current.GetMode() {
	case rule.ModeCF:
		options.Profile = basetypes.FlowCall
	case rule.ModeTF:
		options.Profile = basetypes.FlowTaint
	default:
		return toolscontract.FlowQueryOptions{}, errors.New(unsupportedMode)
	}
	options.MaxDepth = EffectiveDepth(current.MaxDepth, options.MaxDepth)
	options.IncludePotentialCandidates, options.IncludeDynamicCandidates = true, true
	options.Confidence = toolscontract.ConfidenceFilter{Origins: append([]string(nil), input.Confidence.Origins...), States: []string{string(querypolicy.StateResolved), string(querypolicy.StatePotential)}}
	options.EdgeKinds = append([]basetypes.EdgeKind(nil), input.EdgeKinds...)
	if current.EdgeFilters != nil {
		options.Confidence.Origins = append([]string(nil), current.EdgeFilters.Origins...)
		options.EdgeKinds = nil
		for _, kind := range current.EdgeFilters.Kinds {
			options.EdgeKinds = append(options.EdgeKinds, basetypes.EdgeKind(kind))
		}
	}
	options.Packages = append([]string(nil), input.Packages...)
	options.Languages = append([]string(nil), input.Languages...)
	options.NodeKinds = append([]basetypes.NodeKind(nil), input.NodeKinds...)
	options.SourceReturnIndexes = cloneIndexes(input.SourceReturnIndexes)
	options.TargetArgIndexes = cloneIndexes(input.TargetArgIndexes)
	return options, nil
}

// EffectiveDepth applies the rule override and portable maximum to a caller's default.
func EffectiveDepth(ruleDepth, defaultDepth int) int {
	if ruleDepth > 0 {
		defaultDepth = ruleDepth
	}
	return min(defaultDepth, MaxFlowDepth)
}

// endpointIDs preserves the first requested order while excluding incomplete placeholders.
func endpointIDs(endpoints []Endpoint) []string {
	var ids []string
	seen := make(map[string]bool, len(endpoints))
	for _, endpoint := range endpoints {
		if strings.TrimSpace(endpoint.ID) == "" || seen[endpoint.ID] {
			continue
		}
		seen[endpoint.ID] = true
		ids = append(ids, endpoint.ID)
	}
	return ids
}

// endpointIndexes unions independently prepared slot contexts sharing one graph identity.
func endpointIndexes(endpoints []Endpoint, configured map[string][]int, sourceSide bool) map[string][]int {
	result := cloneIndexes(configured)
	for _, endpoint := range endpoints {
		indexes := endpoint.ArgumentIndexes
		if sourceSide {
			indexes = endpoint.ReturnIndexes
		}
		if strings.TrimSpace(endpoint.ID) == "" || len(indexes) == 0 {
			continue
		}
		if result == nil {
			result = make(map[string][]int)
		}
		result[endpoint.ID] = mergeIndexes(result[endpoint.ID], indexes)
	}
	return result
}

// mergeIndexes retains deterministic slot unions without aliasing caller input.
func mergeIndexes(left, right []int) []int {
	seen := make(map[int]bool, len(left)+len(right))
	result := make([]int, 0, len(left)+len(right))
	for _, index := range append(append([]int(nil), left...), right...) {
		if !seen[index] {
			seen[index] = true
			result = append(result, index)
		}
	}
	sort.Ints(result)
	return result
}

// cloneIndexes detaches every configured slot slice.
func cloneIndexes(input map[string][]int) map[string][]int {
	if input == nil {
		return nil
	}
	result := make(map[string][]int, len(input))
	for id, indexes := range input {
		result[id] = append([]int(nil), indexes...)
	}
	return result
}
