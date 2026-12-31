package toolscontract

import (
	"errors"
	"testing"

	"github.com/winezer0/codeindex/shortref"
)

// TestShortReferenceOrdinal rejects cross-snapshot and cross-namespace lookups.
func TestShortReferenceOrdinal(t *testing.T) {
	scope := ReferenceScope{Namespace: "index-a", Snapshot: "revision-1"}
	ref := ShortReference{Scope: scope, Value: "N10"}
	for _, tc := range []struct {
		name  string
		scope ReferenceScope
		kind  shortref.Kind
		want  int64
		err   error
	}{
		{"exact", scope, shortref.Node, 36, nil},
		{"kind", scope, shortref.Path, 0, shortref.ErrInvalid},
		{"snapshot", ReferenceScope{"index-a", "revision-2"}, shortref.Node, 0, ErrRevisionMismatch},
		{"namespace", ReferenceScope{"index-b", "revision-1"}, shortref.Node, 0, ErrRevisionMismatch},
		{"empty", ReferenceScope{}, shortref.Node, 0, ErrRevisionMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ref.Ordinal(tc.scope, tc.kind)
			if got != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("Ordinal: got %d, %v; want %d, %v", got, err, tc.want, tc.err)
			}
		})
	}
	if err := (ReferenceScope{}).Validate(ReferenceScope{}); !errors.Is(err, ErrRevisionMismatch) {
		t.Fatalf("empty scopes matched: %v", err)
	}
}
