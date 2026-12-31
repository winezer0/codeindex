package externalflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestContentFieldKeyIsolation prevents dynamic, integer and dotted property keys from clearing field gaps.
func TestContentFieldKeyIsolation(t *testing.T) {
	for _, test := range []struct {
		name, field, keyKind, key, path string
		known, match                    bool
	}{
		{"literal property", "data", basetypes.ValueKeyString, "data", "", true, true},
		{"other property", "data", basetypes.ValueKeyString, "status", "", true, false},
		{"dynamic key", "data", basetypes.ValueKeyString, "data", "", false, false},
		{"integer key", "1", basetypes.ValueKeyInteger, "1", "", true, false},
		{"dotted literal", "data.name", basetypes.ValueKeyString, "data.name", "", true, false},
		{"actual field path", "data.name", "", "", "data.name", false, true},
		{"field path wins", "data", basetypes.ValueKeyString, "data", "other", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			meta := map[string]any{basetypes.MetaFieldPath: test.path, basetypes.MetaContainerKey: (basetypes.ValueKey{Kind: test.keyKind, Value: test.key}).Identity()}
			if test.known {
				meta[basetypes.MetaContainerKeyState] = basetypes.ValueKeyKnown
			}
			require.Equal(t, test.match, contentFieldMatches(meta, test.field))
		})
	}
}
