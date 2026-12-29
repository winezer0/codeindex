package passes

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// cppTestCallable builds an isolated signature with canonical identity.
func cppTestCallable(name, params, shapes string, required int) *basetypes.Node {
	node := &basetypes.Node{Name: name, Kind: basetypes.KindFunction, Language: basetypes.LanguageCpp,
		Meta: map[string]any{basetypes.MetaCPPSig: name, basetypes.MetaCPPParamTypes: params,
			basetypes.MetaCPPParamShapes: shapes, basetypes.MetaCPPReqParams: required}}
	node.InitNodeID()
	return node
}

// TestCppOverloadSelection verifies exact, promoted, ambiguous and variadic callable identities.
func TestCppOverloadSelection(t *testing.T) {
	integer := cppTestCallable("integer", "int", "", 1)
	decimal := cppTestCallable("decimal", "double", "", 1)
	text := cppTestCallable("text", "string", "", 1)
	cppPointerCandidate := cppTestCallable("pointer", "int", "p", 1)
	optional := cppTestCallable("optional", "int,int", "", 1)
	variadic := cppTestCallable("variadic", "int", "", 1)
	variadic.Meta[basetypes.MetaCPPVariadic] = true
	zero := cppTestCallable("zero", "", "", 0)
	otherZero := cppTestCallable("other_zero", "", "", 0)
	for _, tc := range []struct {
		name       string
		args       []string
		candidates []*basetypes.Node
		want       *basetypes.Node
	}{
		{"exact", []string{"int"}, []*basetypes.Node{decimal, integer}, integer},
		{"promotion", []string{"char"}, []*basetypes.Node{decimal, integer}, integer},
		{"qualified text", []string{"const std::string&"}, []*basetypes.Node{integer, text}, text},
		{"incompatible", []string{"Widget"}, []*basetypes.Node{integer, decimal}, nil},
		{"single incompatible", []string{"Widget"}, []*basetypes.Node{integer}, nil},
		{"single pointer to scalar", []string{"int*"}, []*basetypes.Node{integer}, nil},
		{"pointer overload", []string{"int*"}, []*basetypes.Node{integer, cppPointerCandidate}, cppPointerCandidate},
		{"const removal", []string{"const int*"}, []*basetypes.Node{cppPointerCandidate}, nil},
		{"rvalue cannot bind mutable lvalue", []string{"int&&"}, []*basetypes.Node{cppTestCallable("reference", "int", "l", 1)}, nil},
		{"unknown stays ambiguous", []string{""}, []*basetypes.Node{integer, decimal}, nil},
		{"single unknown", []string{""}, []*basetypes.Node{integer}, nil},
		{"unsupported pointer depth", []string{"int**"}, []*basetypes.Node{cppPointerCandidate}, nil},
		{"same rank", []string{"int"}, []*basetypes.Node{integer, optional}, nil},
		{"defaults", []string{"int", "int"}, []*basetypes.Node{integer, optional}, optional},
		{"variadic", []string{"int", "string"}, []*basetypes.Node{optional, variadic}, variadic},
		{"too few", nil, []*basetypes.Node{integer, variadic}, nil},
		{"too many", []string{"int", "int", "int"}, []*basetypes.Node{integer, optional}, nil},
		{"single zero", nil, []*basetypes.Node{zero}, zero},
		{"ambiguous zero", nil, []*basetypes.Node{zero, otherZero}, nil},
		{"missing signatures", []string{"int"}, []*basetypes.Node{nil, {Kind: basetypes.KindType}, {Kind: basetypes.KindFunction}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) { require.Same(t, tc.want, ResolveCppOverload(tc.args, tc.candidates)) })
	}
}

// TestCppConversionsKeepIndirectionBoundaries checks supported ranks without inventing user conversions.
func TestCppConversionsKeepIndirectionBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, arg, param, argShape, paramShape string
		rank                                   int
	}{
		{"exact", "int", "int", "", "", 0},
		{"pointer mismatch", "int", "int", "p", "", 1 << 30},
		{"pointer", "int", "int", "p", "cp", 0},
		{"promotion", "short", "int", "", "", 1},
		{"arithmetic", "int", "double", "", "", 2},
		{"no pointer arithmetic conversion", "int", "double", "p", "", 1 << 30},
		{"no scalar to pointer", "short", "int", "", "p", 1 << 30},
		{"no const removal", "int", "int", "cp", "p", 1 << 30},
		{"null pointer", "null", "Widget", "", "p", 2},
		{"null bool", "null", "bool", "", "", 3},
		{"pointer bool", "Widget", "bool", "p", "", 2},
		{"void pointer", "Widget", "void", "p", "p", 2},
		{"ellipsis", "Widget", "...", "", "", 5},
		{"unsupported", "Widget", "Other", "", "", 1 << 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.rank, cppConversionRank(tc.arg, tc.param, decodeCppShape(tc.argShape), decodeCppShape(tc.paramShape)))
		})
	}
	require.True(t, decodeCppShape("cl").isLRef)
	require.True(t, decodeCppShape("r").isRRef)
	require.True(t, decodeCppShape("cv").isConst)
	require.False(t, cppDominates([]int{0, 2}, []int{1, 1}))
	require.False(t, cppDominates([]int{1}, []int{1}))
	for _, value := range []any{int(2), int64(2), float64(2), "unknown"} {
		want := 2
		if value == "unknown" {
			want = 0
		}
		require.Equal(t, want, cppMetaInt(map[string]any{"value": value}, "value"))
	}
	_, ok := parseCppCandidate(nil)
	require.False(t, ok)
	_, ok = parseCppCandidate(&basetypes.Node{Meta: map[string]any{}})
	require.False(t, ok)
	sig, ok := parseCppCandidate(cppTestCallable("pointer", "int", "cp", 1))
	require.True(t, ok)
	_, shape := cppParamAt(sig, 0)
	require.True(t, shape.isPointer)
	param, _ := cppParamAt(sig, 2)
	require.Empty(t, param)
}

// TestCppTypeNormalization handles template nesting and qualifiers deterministically.
func TestCppTypeNormalization(t *testing.T) {
	for raw, want := range map[string]string{
		"const std::basic_string<char>&": "string", "volatile unsigned int*": "unsigned",
		"std::vector<std::pair<int,int>>&&": "vector", "std::string_view": "string",
		"uint64_t": "unsigned", "int": "int", "": "", "A>B": "AB",
	} {
		require.Equal(t, want, NormalizeCppType(raw), raw)
	}
}
