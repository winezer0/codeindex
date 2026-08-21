package repoutils

import (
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
