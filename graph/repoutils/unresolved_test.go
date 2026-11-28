package repoutils

import (
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestUnresolvedTargetRequiresCanonicalID(t *testing.T) {
	canonical := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: false}.ToNodeID()
	for _, tc := range []struct {
		name string
		id   string
		want bool
	}{
		{name: "canonical", id: canonical, want: true},
		{name: "repo prefixed canonical", id: "repo::" + canonical, want: true},
		{name: "bare", id: "UNRS::Run", want: false},
		{name: "repo prefixed bare", id: "repo::UNRS::Run", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsUnresolvedTarget(tc.id); got != tc.want {
				t.Fatalf("IsUnresolvedTarget(%q) = %v, want %v", tc.id, got, tc.want)
			}
		})
	}
}
func TestUnresolvedNameRejectsBareID(t *testing.T) {
	if got := UnresolvedName("UNRS::Run"); got != "" {
		t.Fatalf("UnresolvedName(bare) = %q, want empty", got)
	}
}

// legacyParseUnresolvedTarget preserves the previous parsing rules as a differential oracle.
func legacyParseUnresolvedTarget(id string) (basetypes.ToNode, bool) {
	canonical := id
	if !basetypes.IsCanonicalUnresolvedTarget(canonical) {
		idx := strings.Index(id, "::"+basetypes.UnresolvedNodePrefix)
		if idx <= 0 {
			return basetypes.ToNode{}, false
		}
		canonical = id[idx+2:]
	}
	if !basetypes.IsCanonicalUnresolvedTarget(canonical) {
		return basetypes.ToNode{}, false
	}
	return basetypes.ToNodeFromID(canonical), true
}

// TestParseUnresolvedTargetMatchesLegacy checks full targets and prefix fallback boundaries.
func TestParseUnresolvedTargetMatchesLegacy(t *testing.T) {
	maxArgs := 2
	canonical := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", TypeName: "Service",
		FilePath: "src/main.go", StartLine: 12, StartCol: 3, Language: basetypes.LanguageGo,
		ScopeID: "scope::[nested]", PkgName: "pkg", Alias: "%alias", Version: "v1",
		ArgCount: &basetypes.ArityRange{Min: 1, Max: &maxArgs},
	}.ToNodeID()
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: true}.ToNodeID()
	for _, tc := range []struct {
		name string
		id   string
		want bool
	}{
		{"canonical", canonical, true},
		{"prefixed", "repo::" + canonical, true},
		{"nested prefix", "workspace::repo::" + canonical, true},
		{"empty prefix", "::" + canonical, false},
		{"empty", "", false},
		{"bare", basetypes.UnresolvedNodePrefix + "Run", false},
		{"prefixed bare", "repo::" + basetypes.UnresolvedNodePrefix + "Run", false},
		{"resolved", resolved, false},
		{"prefixed resolved", "repo::" + resolved, false},
		{"resolved prefix then unresolved", resolved + "::" + canonical, true},
		{"first marker is malformed", "repo::" + basetypes.UnresolvedNodePrefix + "bad::" + canonical, false},
		{"trailing garbage", canonical + "bad", false},
		{"invalid escape", strings.Replace(canonical, "%25", "%GG", 1), false},
		{"unknown field", canonical + "::[Unknown:bad]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, wantOK := legacyParseUnresolvedTarget(tc.id)
			got, gotOK := ParseUnresolvedTarget(tc.id)
			if gotOK != tc.want || gotOK != wantOK || !reflect.DeepEqual(got, want) {
				t.Fatalf("ParseUnresolvedTarget(%q) = (%+v, %v), want (%+v, %v), accepted %v", tc.id, got, gotOK, want, wantOK, tc.want)
			}
		})
	}
}

// FuzzParseUnresolvedTargetMatchesLegacy compares arbitrary IDs with the previous parser.
func FuzzParseUnresolvedTargetMatchesLegacy(f *testing.F) {
	canonical := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", Language: basetypes.LanguageGo}.ToNodeID()
	for _, id := range []string{"", canonical, "repo::" + canonical, "::" + canonical, "repo::UNRS::bad::" + canonical, "NODE::[function]::[Run]::[]::[0]::[0]", canonical + "::[Unknown:bad]"} {
		f.Add(id)
	}
	f.Fuzz(func(t *testing.T, id string) {
		want, wantOK := legacyParseUnresolvedTarget(id)
		got, gotOK := ParseUnresolvedTarget(id)
		if gotOK != wantOK || !reflect.DeepEqual(got, want) {
			t.Fatalf("ParseUnresolvedTarget(%q) = (%+v, %v), want (%+v, %v)", id, got, gotOK, want, wantOK)
		}
	})
}

var benchmarkUnresolvedTarget basetypes.ToNode
var benchmarkUnresolvedTargetOK bool

// BenchmarkParseUnresolvedTarget compares decoding costs with the frozen previous parser.
func BenchmarkParseUnresolvedTarget(b *testing.B) {
	canonical := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", TypeName: "Service", Language: basetypes.LanguageGo, ScopeID: "scope", PkgName: "pkg"}.ToNodeID()
	for _, input := range []struct{ name, id string }{
		{"canonical", canonical},
		{"prefixed", "repo::" + canonical},
		{"invalid", "repo::UNRS::bad"},
	} {
		b.Run(input.name, func(b *testing.B) {
			for _, impl := range []struct {
				name  string
				parse func(string) (basetypes.ToNode, bool)
			}{{"legacy", legacyParseUnresolvedTarget}, {"current", ParseUnresolvedTarget}} {
				b.Run(impl.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						benchmarkUnresolvedTarget, benchmarkUnresolvedTargetOK = impl.parse(input.id)
					}
				})
			}
		})
	}
}
