package contractmodel

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestBindProvider verifies atomic binding metadata and ownership preservation.
func TestBindProvider(t *testing.T) {
	for _, class := range []basetypes.ModuleClass{basetypes.ModuleUnknown, basetypes.ModuleLocalProject, basetypes.ModuleWorkspace, basetypes.ModuleDependency} {
		t.Run(fmt.Sprint(class), func(t *testing.T) {
			provider := &basetypes.Node{ID: "provider", ModuleClass: class}
			node := &basetypes.Node{Kind: basetypes.KindContract, Meta: map[string]any{
				basetypes.MetaRole: string(RoleProvider), basetypes.MetaContractBindingStatus: string(basetypes.ContractBindingInvalid),
				basetypes.MetaContractBindingReason: "missing_symbol_id", basetypes.MetaContractBindingCandidates: []string{"old"},
			}}
			BindProvider(node, provider)
			require.Equal(t, class, node.ModuleClass)
			require.Equal(t, map[string]any{basetypes.MetaRole: string(RoleProvider), basetypes.MetaSymbolID: "provider", basetypes.MetaContractBindingStatus: string(basetypes.ContractBindingResolved)}, node.Meta)
			BindProvider(node, &basetypes.Node{ID: "provider", ModuleClass: basetypes.ModuleGenerated})
			if class != basetypes.ModuleUnknown {
				require.Equal(t, class, node.ModuleClass)
			}
		})
	}
	consumer := &basetypes.Node{Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaRole: string(RoleConsumer)}}
	BindProvider(consumer, &basetypes.Node{ID: "caller", ModuleClass: basetypes.ModuleLocalProject})
	require.Equal(t, basetypes.ModuleUnknown, consumer.ModuleClass)
	require.Equal(t, map[string]any{basetypes.MetaRole: string(RoleConsumer)}, consumer.Meta)
	BindProvider(nil, nil)
	BindProvider(consumer, nil)
	BindProvider(consumer, &basetypes.Node{})
}
