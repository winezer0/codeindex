package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCatalogNamespaceCallableKind preserves receivers and missing import evidence while aligning package functions.
func TestCatalogNamespaceCallableKind(t *testing.T) {
	for _, test := range []struct {
		name, receiverType, receiver, member string
		explicit                             bool
		want                                 basetypes.NodeKind
	}{
		{"namespace", "", "", "get", true, basetypes.KindFunction},
		{"wildcard namespace", "*", "", "get", true, basetypes.KindFunction},
		{"concrete receiver", "Client", "", "get", true, basetypes.KindMethod},
		{"actual value", "", "client", "get", true, basetypes.KindMethod},
		{"no import proof", "", "", "get", false, basetypes.KindMethod},
		{"unknown member", "", "", "unknown", true, basetypes.KindMethod},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaReceiver: test.receiver}}
			if test.explicit {
				edge.ResolutionEvidence = basetypes.EvidenceExplicitImport
			}
			target := basetypes.ToNode{NodeKind: basetypes.KindMethod, TypeName: test.receiverType}
			require.Equal(t, test.want, catalogNamespaceCallableKind(edge, target, basetypes.LanguageJavaScript, "axios", test.member))
		})
	}
}
