package contracts

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestRouterEvidenceRetainsAlternativeAncestors verifies ambiguity preserves both possible controls.
func TestRouterEvidenceRetainsAlternativeAncestors(t *testing.T) {
	child := routerContextKey{file: "routes.go", scope: "setup", symbol: "child"}
	one, two := child, child
	one.symbol, two.symbol = "one", "two"
	first := basetypes.RouteParticipant{Expression: "firstAuth", SourceFile: "routes.go", Line: 1, Column: 1, Position: 1}
	second := basetypes.RouteParticipant{Expression: "secondAuth", SourceFile: "routes.go", Line: 2, Column: 1, Position: 1}
	relations := map[routerContextKey][]routerRelation{
		child: {{parent: one, kind: basetypes.RouterOperationMount, prefix: "/one"}, {parent: two, kind: basetypes.RouterOperationMount, prefix: "/two"}},
		one:   {{kind: basetypes.RouterOperationUse, participants: []basetypes.RouteParticipant{first}}},
		two:   {{kind: basetypes.RouterOperationUse, participants: []basetypes.RouteParticipant{second}}},
	}
	prefix, diagnostics, participants := resolveRouterEvidence(child, relations)
	require.Empty(t, prefix)
	require.Equal(t, []string{basetypes.RouterDiagnosticUnresolvedRouter}, diagnostics)
	require.Equal(t, []basetypes.RouteParticipant{first, second}, participants)
}

// TestRouterEvidenceDoesNotImportUnrelatedGlobalUse blocks same-name router collisions.
func TestRouterEvidenceDoesNotImportUnrelatedGlobalUse(t *testing.T) {
	key := routerContextKey{file: "one.js", scope: "file-one", symbol: "app"}
	other := routerContextKey{file: "two.js", scope: "file-two", symbol: "app"}
	relations := map[routerContextKey][]routerRelation{other: {{kind: basetypes.RouterOperationUse, participants: []basetypes.RouteParticipant{{Expression: "auth"}}}}}
	_, diagnostics, participants := resolveRouterEvidence(key, relations)
	require.Empty(t, diagnostics)
	require.Empty(t, participants)
}

// TestRouterEvidenceDoesNotCrossFrameworks blocks same-name mounts from unrelated frameworks.
func TestRouterEvidenceDoesNotCrossFrameworks(t *testing.T) {
	for _, test := range []struct{ language, framework string }{
		{basetypes.LanguageTypeScript, basetypes.FrameworkFastify},
		{basetypes.LanguageJavaScript, basetypes.FrameworkExpress},
	} {
		t.Run(test.language+test.framework, func(t *testing.T) {
			key := routerContextKey{language: basetypes.LanguageTypeScript, framework: basetypes.FrameworkExpress, file: "real.ts", scope: "real", symbol: "real"}
			other := key
			other.file, other.scope, other.language, other.framework = "mount.ts", "mount", test.language, test.framework
			relations := map[routerContextKey][]routerRelation{other: {{kind: basetypes.RouterOperationMount, prefix: "/wrong", participants: []basetypes.RouteParticipant{{Expression: "wrongAuth"}}}}}
			prefix, diagnostics, participants := resolveRouterEvidence(key, relations)
			require.Empty(t, prefix)
			require.Empty(t, diagnostics)
			require.Empty(t, participants)
		})
	}
}
