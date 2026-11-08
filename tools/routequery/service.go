// Package routequery composes route binding with canonical call-flow queries.
package routequery

import (
	"context"
	"errors"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// FlowQuerier is the only lower-level query capability required by Service.
type FlowQuerier interface {
	QueryFlowPaths(context.Context, toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error)
}

// RouteLister discovers authoritative route contracts when callers do not
// already have route node IDs.
type RouteLister interface {
	QueryRoutes(context.Context, toolscontract.RouteQueryRequest) (toolscontract.RouteQueryResult, error)
}

// Service performs route-to-sink query composition without owning a graph.
type Service struct {
	flow   FlowQuerier
	routes RouteLister
}

// New creates a route-to-sink query service.
func New(flow FlowQuerier, routes RouteLister) (*Service, error) {
	if flow == nil {
		return nil, errors.New("routequery: nil flow querier")
	}
	return &Service{flow: flow, routes: routes}, nil
}

// Query proves route-to-sink reachability with the canonical FlowCall profile.
func (s *Service) Query(ctx context.Context, req toolscontract.RouteSinkRequest) (toolscontract.RouteSinkResult, error) {
	routeIDs := append([]string(nil), req.RouteIDs...)
	if len(routeIDs) == 0 && s.routes != nil {
		routes, err := s.routes.QueryRoutes(ctx, toolscontract.RouteQueryRequest{ScopeFilter: req.Scope, Paths: req.Paths, Languages: req.Languages})
		if err != nil {
			return toolscontract.RouteSinkResult{}, err
		}
		for _, route := range routes.Routes {
			if route.Route.ID != "" {
				routeIDs = append(routeIDs, route.Route.ID)
			}
		}
	}
	if len(routeIDs) == 0 {
		return toolscontract.RouteSinkResult{Flow: toolscontract.FlowPathResult{
			FlowEvidence: toolscontract.FlowEvidence{Profile: basetypes.FlowCall,
				Gaps: []toolscontract.Gap{{Code: toolscontract.GapRouteNotFound}},
			},
		}}, nil
	}
	flow, err := s.flow.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
		SourceIDs: routeIDs,
		TargetIDs: req.SinkIDs,
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			WorkspaceID:                req.Scope.WorkspaceID,
			RepoPrefix:                 req.Scope.RepoPrefix,
			ProjectID:                  req.Scope.ProjectID,
			ScopeID:                    req.Scope.ScopeID,
			Package:                    req.Scope.Package,
			Language:                   req.Scope.Language,
			IncludePotentialCandidates: req.IncludePotentialCandidates,
			IncludeDynamicCandidates:   req.IncludeDynamicCandidates,
			Confidence:                 req.Confidence,
			IncludeEvidenceEdges:       req.IncludeEvidenceEdges,
			MaxDepth:                   req.MaxDepth,
			Limit:                      req.Limit,
			ScanBudget:                 req.ScanBudget,
			MaxCandidateBranches:       req.MaxCandidateBranches,
		},
	})
	if err != nil {
		return toolscontract.RouteSinkResult{}, err
	}
	result := toolscontract.RouteSinkResult{Flow: flow}
	for _, path := range flow.Paths {
		if len(path.NodeIDs) < 2 {
			continue
		}
		binding := toolscontract.RouteSinkBinding{RouteID: path.NodeIDs[0], SinkID: path.NodeIDs[len(path.NodeIDs)-1], Path: path}
		if len(path.Edges) > 0 && path.Edges[0].Kind == basetypes.EdgeRouteToHandler {
			binding.HandlerID = path.Edges[0].To
		}
		result.Bindings = append(result.Bindings, binding)
	}
	return result, nil
}
