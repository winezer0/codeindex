package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestReceiverValueHintAdmitsBoundCalls retains receiver identity even without a textual name or type.
func TestReceiverValueHintAdmitsBoundCalls(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   string
		values []string
		want   bool
	}{
		{"bound value", basetypes.CallReceiverBound, []string{"local"}, true},
		{"explicit value", basetypes.CallReceiverExplicit, []string{"local"}, true},
		{"missing value", basetypes.CallReceiverBound, nil, false},
		{"unknown mode", "", []string{"local"}, true},
		{"ambiguous values retain boundary routing", "", []string{"first", "second"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, hasReceiverHint(&basetypes.Edge{Meta: map[string]any{basetypes.MetaCallReceiverMode: tc.mode, basetypes.MetaCallReceiverValues: tc.values}}))
		})
	}
}
