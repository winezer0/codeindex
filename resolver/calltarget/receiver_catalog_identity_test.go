package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestBuiltinReceiverRespectsExactPackage keeps dependency and local homonyms out of standard-library models.
func TestBuiltinReceiverRespectsExactPackage(t *testing.T) {
	for _, test := range []struct {
		name, packagePath string
		known             bool
	}{
		{"standard", "net/http", true},
		{"dependency", "github.com/valyala/fasthttp", false},
		{"local", "example.test/local", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{SourceFile: "main.go", To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Do", Language: basetypes.LanguageGo}).InitToNodeID(), Meta: map[string]any{basetypes.MetaImportPath: test.packagePath}}
			spec, known := builtinMethod("Client", "Do", edge)
			require.Equal(t, test.known, known)
			if known {
				require.Equal(t, test.packagePath, spec.pkgName)
			}
		})
	}
}
