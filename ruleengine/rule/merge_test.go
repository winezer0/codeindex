package rule

import (
	"reflect"
	"testing"
)

// TestMergeCatalogs verifies precedence, source switches and failure isolation.
func TestMergeCatalogs(t *testing.T) {
	builtin := CatalogEntry{Rule: catalogTestRule("shared", "builtin"), Revision: "builtin-revision"}
	user := CatalogEntry{Rule: catalogTestRule("shared", "user"), Revision: "user-revision"}
	independent := CatalogEntry{Rule: catalogTestRule("another", "user")}
	invalid := user
	invalid.Rule.ID = "invalid/id"
	tests := []struct {
		name            string
		builtins, users []CatalogEntry
		enabled         bool
		disabled        []string
		want            []CatalogEntry
		fail            bool
	}{
		{name: "user replaces whole definition", builtins: []CatalogEntry{builtin}, users: []CatalogEntry{user}, enabled: true, want: []CatalogEntry{{Rule: user.Rule, Origin: "user", Revision: user.Revision, Overridden: true, BuiltinRevision: builtin.Revision}}},
		{name: "disabled ID never falls back", builtins: []CatalogEntry{builtin}, users: []CatalogEntry{user}, enabled: true, disabled: []string{"shared"}, want: []CatalogEntry{}},
		{name: "builtin switch preserves user", builtins: []CatalogEntry{builtin}, users: []CatalogEntry{user}, want: []CatalogEntry{{Rule: user.Rule, Origin: "user", Revision: user.Revision}}},
		{name: "builtin switch excludes builtin", builtins: []CatalogEntry{builtin}, want: []CatalogEntry{}},
		{name: "restore builtin", builtins: []CatalogEntry{builtin}, enabled: true, want: []CatalogEntry{{Rule: builtin.Rule, Origin: "builtin", Revision: builtin.Revision}}},
		{name: "same names distinct IDs sorted", users: []CatalogEntry{user, independent}, want: []CatalogEntry{{Rule: independent.Rule, Origin: "user"}, {Rule: user.Rule, Origin: "user", Revision: user.Revision}}},
		{name: "duplicate users", users: []CatalogEntry{user, user}, fail: true},
		{name: "duplicate builtins", builtins: []CatalogEntry{builtin, builtin}, enabled: true, fail: true},
		{name: "invalid override cannot fall back", builtins: []CatalogEntry{builtin}, users: []CatalogEntry{invalid}, enabled: true, fail: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := MergeCatalogs(test.builtins, test.users, test.enabled, test.disabled)
			if (err != nil) != test.fail {
				t.Fatalf("error = %v, want failure %v", err, test.fail)
			}
			if !test.fail && !reflect.DeepEqual(got, test.want) {
				t.Fatalf("entries = %#v, want %#v", got, test.want)
			}
		})
	}
}
