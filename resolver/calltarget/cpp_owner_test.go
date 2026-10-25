package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
)

// TestCppOutOfLineOwner requires a qualified definition and the exact included declaring class.
func TestCppOutOfLineOwner(t *testing.T) {
	for _, mode := range []string{"valid", "other class", "other scope", "other project", "inline", "missing include", "later include"} {
		t.Run(mode, func(t *testing.T) {
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindMethod)
			target := builtinBoundaryNode(t, "hidden", "api.hpp", basetypes.LanguageCpp, basetypes.KindMethod)
			caller.StartLine = 3
			caller.UnitID, target.UnitID = "caller.cpp", "api.hpp"
			caller.TypeName, target.TypeName = "demo::A", "demo::A"
			caller.Meta = map[string]any{basetypes.MetaCPPOutOfLine: true}
			target.Meta = map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}
			key := importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, bindingsByFile: map[importBindingFileKey][]graph_store.ImportBinding{key: {{Language: basetypes.LanguageCpp, TargetUnitID: target.UnitID, ResolutionState: basetypes.ResolutionResolved, StartLine: 1}}}}
			switch mode {
			case "other class":
				caller.TypeName = "other::A"
			case "other scope":
				target.ScopeID = "other"
			case "other project":
				target.ProjectID = "other"
			case "inline":
				delete(caller.Meta, basetypes.MetaCPPOutOfLine)
			case "missing include":
				ctx.bindingsByFile = nil
			case "later include":
				ctx.bindingsByFile[key][0].StartLine = 4
			}
			require.Equal(t, mode == "valid", cppSameDeclaredOwner(ctx, caller, target))
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
			decision := callablePolicyDecision(ctx, edge, target, basetypes.LanguageCpp)
			if mode == "valid" {
				require.NotEqual(t, callablepolicy.Rejected, decision.Compatibility)
			} else {
				require.Equal(t, callablepolicy.Rejected, decision.Compatibility)
			}
		})
	}
}
