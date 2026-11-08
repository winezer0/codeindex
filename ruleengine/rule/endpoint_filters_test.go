package rule

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestEndpointFiltersAllows preserves kind/package conjunction and explicit empty-value boundaries.
func TestEndpointFiltersAllows(t *testing.T) {
	for _, test := range []struct {
		name              string
		filters           *EndpointFilters
		kind, packageName string
		want              bool
	}{
		{"unrestricted", nil, "", "", true},
		{"empty", &EndpointFilters{}, "", "", true},
		{"kind", &EndpointFilters{Kinds: []string{string(basetypes.KindFunction)}}, "FUNCTION", "app", true},
		{"kind_mismatch", &EndpointFilters{Kinds: []string{string(basetypes.KindMethod)}}, string(basetypes.KindFunction), "app", false},
		{"kind_is_exact", &EndpointFilters{Kinds: []string{"function "}}, string(basetypes.KindFunction), "app", false},
		{"package", &EndpointFilters{Packages: []string{"missing", " APP/ "}}, "", "repo/app/sub", true},
		{"package_mismatch", &EndpointFilters{Packages: []string{"app/"}}, "", "repo/other/sub", false},
		{"blank_package", &EndpointFilters{Packages: []string{" "}}, "", "repo/app", false},
		{"missing_package", &EndpointFilters{Packages: []string{"app"}}, "", "", false},
		{"conjunction", &EndpointFilters{Kinds: []string{string(basetypes.KindMethod), string(basetypes.KindFunction)}, Packages: []string{"app"}}, string(basetypes.KindFunction), "app", true},
		{"conjunction_rejects_package", &EndpointFilters{Kinds: []string{string(basetypes.KindFunction)}, Packages: []string{"other"}}, string(basetypes.KindFunction), "app", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.filters.Allows(test.kind, test.packageName); got != test.want {
				t.Fatalf("allowed=%v; want %v", got, test.want)
			}
		})
	}
}
