package contracts

import (
	"maps"
	"slices"

	"github.com/winezer0/parser/basetypes"
)

const maxRouterContextNodes = 128

type routerEvidenceWalk struct {
	relations    map[routerContextKey][]routerRelation
	seen         map[basetypes.RouteParticipant]bool
	participants []basetypes.RouteParticipant
	diagnostics  []string
	parts        []string
	prefixKnown  bool
	nodes        int
}

// visit retains possible ancestor registrations even when multiple mounts prevent a unique path.
func (walk *routerEvidenceWalk) visit(key routerContextKey, depth int, ancestors map[routerContextKey]bool) {
	if depth >= maxRouterContextDepth || walk.nodes >= maxRouterContextNodes {
		walk.diagnostic(basetypes.RouterDiagnosticContextTruncated)
		return
	}
	if ancestors[key] {
		walk.diagnostic(basetypes.RouterDiagnosticContextCycle)
		return
	}
	walk.nodes++
	parents := walk.registrations(routerRelationsForKey(key, walk.relations))
	if len(parents) > 1 {
		walk.diagnostic(basetypes.RouterDiagnosticUnresolvedRouter)
		walk.prefixKnown = false
	}
	ancestors = maps.Clone(ancestors)
	if ancestors == nil {
		ancestors = make(map[routerContextKey]bool)
	}
	ancestors[key] = true
	for _, parent := range parents {
		if parent.state == basetypes.RouterResolutionDynamic {
			walk.diagnostic(basetypes.RouterDiagnosticDynamicPath)
			walk.prefixKnown = false
		}
		if parent.kind == basetypes.RouterOperationMount && parent.state == basetypes.RouterResolutionCandidate {
			walk.diagnostic(basetypes.RouterDiagnosticExternalMount)
		}
		if walk.prefixKnown {
			walk.parts = append([]string{parent.prefix}, walk.parts...)
		}
		walk.visit(parent.parent, depth+1, ancestors)
	}
}

// registrations collects source occurrences without treating alternative contexts as execution order.
func (walk *routerEvidenceWalk) registrations(matches []routerRelation) []routerRelation {
	var parents []routerRelation
	for _, relation := range matches {
		for _, participant := range relation.participants {
			if !walk.seen[participant] {
				walk.participants = append(walk.participants, participant)
				walk.seen[participant] = true
			}
		}
		if relation.kind != basetypes.RouterOperationUse && relation.kind != basetypes.RouterOperationGlobal {
			parents = append(parents, relation)
		}
	}
	return parents
}

// diagnostic preserves each bounded-traversal uncertainty once.
func (walk *routerEvidenceWalk) diagnostic(code string) {
	if !slices.Contains(walk.diagnostics, code) {
		walk.diagnostics = append(walk.diagnostics, code)
	}
}
