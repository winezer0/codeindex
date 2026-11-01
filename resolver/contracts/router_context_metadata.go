package contracts

import (
	"slices"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// restoreRouterSourceMetadata separates parser observations from replaceable derived facts.
func restoreRouterSourceMetadata(meta map[string]any) {
	source, recorded := meta[basetypes.MetaRouterSourceMetadata].(map[string]any)
	if !recorded {
		source = make(map[string]any)
		for _, key := range routerSourceMetadataKeys() {
			if value, exists := meta[key]; exists {
				source[key] = value
			}
		}
		meta[basetypes.MetaRouterSourceMetadata] = graphcopy.CloneMeta(source)
	}
	for _, key := range routerSourceMetadataKeys() {
		delete(meta, key)
	}
	for key, value := range graphcopy.CloneMeta(source) {
		meta[key] = value
	}
}

// routerSourceMetadataKeys identifies source-owned metadata modified during composition.
func routerSourceMetadataKeys() []string {
	return []string{basetypes.MetaRouterDiagnostics, basetypes.MetaRouteParticipantState}
}

// applyRouterDiagnostics retains parser diagnostics while replacing composition diagnostics.
func applyRouterDiagnostics(meta map[string]any, diagnostics []string) {
	values := slices.Clone(routeMetadataStrings(meta[basetypes.MetaRouterDiagnostics]))
	for _, diagnostic := range diagnostics {
		if !slices.Contains(values, diagnostic) {
			values = append(values, diagnostic)
		}
	}
	delete(meta, basetypes.MetaRouterDiagnostics)
	if len(values) > 0 {
		meta[basetypes.MetaRouterDiagnostics] = values
	}
}

// clearRouterProjectionMetadata removes obsolete derived values before copying a fresh contract.
func clearRouterProjectionMetadata(meta map[string]any) {
	for _, key := range routerSourceMetadataKeys() {
		delete(meta, key)
	}
	delete(meta, basetypes.MetaRouteParticipants)
	delete(meta, basetypes.MetaRouteParticipantAlternatives)
	delete(meta, basetypes.MetaRouterSourceMetadata)
}
