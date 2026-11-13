package flowhttp

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
)

// flowConfidenceFilter owns typed HTTP filter inputs; nativeFlowOptions translates them once.
type flowConfidenceFilter struct {
	Origins []string
	States  []basetypes.QueryResolutionState
}

func requestConfidenceFilter(r *http.Request) (flowConfidenceFilter, error) {
	if r == nil {
		return flowConfidenceFilter{}, nil
	}
	return newConfidenceFilter(httpapi.Split(r, "origins"), splitStates(r, "states"))
}

func (input flowSearchRequest) confidenceFilter() (flowConfidenceFilter, error) {
	return newConfidenceFilter(input.Origins, input.States)
}

func splitStates(r *http.Request, key string) []basetypes.QueryResolutionState {
	values := httpapi.Split(r, key)
	result := make([]basetypes.QueryResolutionState, 0, len(values))
	for _, value := range values {
		result = append(result, basetypes.QueryResolutionState(strings.TrimSpace(value)))
	}
	return result
}

func newConfidenceFilter(origins []string, states []basetypes.QueryResolutionState) (flowConfidenceFilter, error) {
	filter := flowConfidenceFilter{}
	seenOrigins := make(map[string]struct{}, len(origins))
	for _, value := range origins {
		origin := strings.TrimSpace(value)
		if !basetypes.IsKnownOrigin(origin) {
			return flowConfidenceFilter{}, fmt.Errorf("unsupported edge origin %q", origin)
		}
		if _, exists := seenOrigins[origin]; exists {
			continue
		}
		seenOrigins[origin] = struct{}{}
		filter.Origins = append(filter.Origins, origin)
	}
	seen := make(map[basetypes.QueryResolutionState]struct{}, len(states))
	for _, value := range states {
		if !basetypes.IsQueryResolutionState(value) {
			return flowConfidenceFilter{}, fmt.Errorf("unsupported resolution state %q", value)
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		filter.States = append(filter.States, value)
	}
	return filter, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == target {
			return true
		}
	}
	return false
}
