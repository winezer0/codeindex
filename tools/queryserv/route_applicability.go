package queryserv

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const routePatternMarkers = "*:{}()?[]\\%"

// filterExcludedMiddleware removes legacy context candidates only when every bound observation excludes them.
func filterExcludedMiddleware(route *toolscontract.RouteInfo) {
	allowed := make(map[string]bool)
	sequences := append([][]basetypes.RouteParticipant{route.Participants}, route.ParticipantAlternatives...)
	for _, sequence := range sequences {
		for _, participant := range sequence {
			if participant.Role != basetypes.RouteParticipantRoleMiddleware {
				continue
			}
			if participant.BindingState != basetypes.RouteReferenceResolved || participant.TargetID == "" {
				return
			}
			allowed[participant.TargetID] = allowed[participant.TargetID] || participant.Applicability != basetypes.RouteApplicabilityExcluded
		}
	}
	route.Middleware = slices.DeleteFunc(route.Middleware, func(node toolscontract.NodeInfo) bool {
		applicable, observed := allowed[node.ID]
		return observed && !applicable
	})
}

// projectRouteApplicability retains every registration and annotates proven exclusions conservatively.
func projectRouteApplicability(route *basetypes.Node, path string, participants []basetypes.RouteParticipant) {
	framework, _ := route.Meta[basetypes.MetaFramework].(string)
	router, _ := route.Meta[basetypes.MetaRouterSymbol].(string)
	for index := range participants {
		participant := &participants[index]
		participant.Applicability = basetypes.RouteApplicabilityUnknown
		participant.ApplicabilityReason = basetypes.RouteApplicabilityScopeUnknown
		if participant.Registration == "" {
			participant.Applicability = basetypes.RouteApplicabilityCandidate
			participant.ApplicabilityReason = ""
			continue
		}
		if filepath.ToSlash(participant.SourceFile) != filepath.ToSlash(route.FilePath) {
			continue
		}
		if framework == basetypes.FrameworkGin && participant.RegistrationLine > route.StartLine && route.StartLine > 0 {
			participant.Applicability = basetypes.RouteApplicabilityExcluded
			participant.ApplicabilityReason = basetypes.RouteApplicabilityRegisteredLater
			continue
		}
		if framework != basetypes.FrameworkExpress || participant.ScopePath == "" {
			continue
		}
		if participant.ScopeRouter == "" || participant.ScopeRouter != router {
			continue
		}
		localPath, _ := route.Meta[basetypes.MetaRouterRawPath].(string)
		if localPath == "" {
			localPath = path
		}
		if !literalRoutePath(participant.ScopePath) || !literalRoutePath(localPath) {
			continue
		}
		prefix := strings.TrimRight(participant.ScopePath, "/")
		prefix, localPath = strings.ToLower(prefix), strings.ToLower(localPath)
		if localPath != prefix && !strings.HasPrefix(localPath, prefix+"/") {
			participant.Applicability = basetypes.RouteApplicabilityExcluded
			participant.ApplicabilityReason = basetypes.RouteApplicabilityPathMismatch
		}
	}
}

// literalRoutePath rejects patterns before considering a static prefix exclusion.
func literalRoutePath(value string) bool {
	return strings.HasPrefix(value, "/") && !strings.ContainsAny(value, routePatternMarkers)
}
