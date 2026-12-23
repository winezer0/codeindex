package entrydedup

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// prefixCandidates builds complete execution occurrences without external fixtures.
func prefixCandidates() (Candidate, Candidate) {
	route := Candidate{RootID: "route", RootKind: basetypes.KindContract, Canonical: true,
		BindingKey: "GET /exec@main.go:8", GroupKey: "execution", FilePath: "main.go", Line: 8,
		Nodes:       []string{"route", "handler", "child", "sink"},
		Edges:       []string{string(basetypes.EdgeRouteToHandler), string(basetypes.EdgeCalls), string(basetypes.EdgeCalls)},
		Occurrences: []string{"registration", "main.go:19:2:child", "child.go:8:2:sink"},
		StableKey:   "route", Confidence: 0.5}
	handler := Candidate{RootID: "handler", RootKind: basetypes.KindFunction, GroupKey: "execution",
		Nodes: []string{"handler", "child", "sink"}, Edges: []string{string(basetypes.EdgeCalls), string(basetypes.EdgeCalls)},
		Occurrences: []string{"main.go:19:2:child", "child.go:8:2:sink"}, StableKey: "handler", Confidence: 1}
	return route, handler
}

// TestRetainAPIPrefix verifies route priority and conservative identity boundaries.
func TestRetainAPIPrefix(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Candidate, *Candidate)
		merge  bool
	}{
		{"equivalent", func(*Candidate, *Candidate) {}, true},
		{"method", func(_ *Candidate, c *Candidate) { c.RootKind = basetypes.KindMethod }, true},
		{"closure", func(_ *Candidate, c *Candidate) { c.RootKind = basetypes.KindClosure }, true},
		{"query boundary", func(_ *Candidate, c *Candidate) { c.GroupKey = "another" }, false},
		{"unknown boundary", func(r *Candidate, c *Candidate) { r.GroupKey, c.GroupKey = "", "" }, false},
		{"different call site", func(_ *Candidate, c *Candidate) { c.Occurrences[0] = "main.go:20:2:child" }, false},
		{"unknown occurrence", func(_ *Candidate, c *Candidate) { c.Occurrences[0] = "" }, false},
		{"missing occurrences", func(_ *Candidate, c *Candidate) { c.Occurrences = nil }, false},
		{"branch", func(_ *Candidate, c *Candidate) { c.Nodes[1] = "interface" }, false},
		{"endpoint", func(_ *Candidate, c *Candidate) { c.Nodes[2] = "other sink" }, false},
		{"data source", func(_ *Candidate, c *Candidate) { c.RootKind = basetypes.KindLocal }, false},
		{"data flow", func(_ *Candidate, c *Candidate) { c.Edges[0] = string(basetypes.EdgeValueFlow) }, false},
		{"truncated route", func(r *Candidate, _ *Candidate) { r.Incomplete = true }, false},
		{"truncated suffix", func(_ *Candidate, c *Candidate) { c.Incomplete = true }, false},
		{"unresolved route", func(r *Candidate, _ *Candidate) { r.Canonical = false }, false},
		{"missing binding", func(r *Candidate, _ *Candidate) { r.BindingKey = "" }, false},
		{"invalid route shape", func(r *Candidate, _ *Candidate) { r.Nodes = r.Nodes[:2] }, false},
		{"invalid suffix shape", func(_ *Candidate, c *Candidate) { c.Nodes = c.Nodes[:1] }, false},
		{"unknown route occurrence", func(r *Candidate, _ *Candidate) { r.Occurrences = nil }, false},
		{"recursive suffix", func(_ *Candidate, c *Candidate) {
			c.Nodes = []string{"handler", "child", "child", "sink"}
			c.Edges = append(c.Edges, string(basetypes.EdgeCalls))
			c.Occurrences = append(c.Occurrences, "recursive")
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			route, handler := prefixCandidates()
			test.change(&route, &handler)
			for _, reverse := range []bool{false, true} {
				inputs := []Candidate{handler, route}
				primary, alternative := 1, 0
				if reverse {
					inputs = []Candidate{route, handler}
					primary, alternative = 0, 1
				}
				got := Retain(inputs)
				if test.merge {
					want := []Selection{{Primary: primary, Alternatives: []int{alternative}}}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("Retain() = %+v, want %+v", got, want)
					}
				} else if len(got) != 2 || len(got[0].Alternatives) != 0 || len(got[1].Alternatives) != 0 {
					t.Fatalf("independent paths changed: %+v", got)
				}
			}
		})
	}
}

// TestRetainSharedHandlerDoesNotChooseArbitraryRoute preserves ambiguous registrations.
func TestRetainSharedHandlerDoesNotChooseArbitraryRoute(t *testing.T) {
	route, handler := prefixCandidates()
	other := route
	other.BindingKey, other.StableKey = "POST /other@main.go:9", "other"
	want := []Selection{{Primary: 1}, {Primary: 2}, {Primary: 0}}
	if got := Retain([]Candidate{route, handler, other}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Retain() = %+v, want %+v", got, want)
	}
}

// TestRetainAliasBeforeSuffix removes entry aliases before checking route ownership.
func TestRetainAliasBeforeSuffix(t *testing.T) {
	route, handler := prefixCandidates()
	event := route
	event.RootKind, event.Canonical, event.StableKey = basetypes.KindEvent, false, "event"
	event.Nodes = append([]string(nil), route.Nodes...)
	event.Nodes[0] = "event"
	want := []Selection{{Primary: 2, Alternatives: []int{0, 1}}}
	if got := Retain([]Candidate{handler, event, route}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Retain() = %+v, want %+v", got, want)
	}
}

// TestEntryPreferenceOrder checks that priority never falls back to shorter high confidence paths.
func TestEntryPreferenceOrder(t *testing.T) {
	route, handler := prefixCandidates()
	longer := handler
	longer.Edges = append(append([]string(nil), handler.Edges...), string(basetypes.EdgeCalls))
	longer.Confidence = 0.1
	if !preferred(route, longer) || !preferred(longer, handler) {
		t.Fatal("API and length priority changed")
	}
	stronger := handler
	stronger.Confidence = 2
	if !preferred(stronger, handler) {
		t.Fatal("confidence tie breaker changed")
	}
	stable := handler
	stable.StableKey = "a"
	if !preferred(stable, handler) {
		t.Fatal("stable ordering changed")
	}
}

// TestRetainDoesNotBroadenLegacyContractComparison preserves occurrence-sensitive consumers.
func TestRetainDoesNotBroadenLegacyContractComparison(t *testing.T) {
	route, _ := prefixCandidates()
	other := route
	other.StableKey = "other"
	other.Occurrences = nil
	route.Occurrences = nil
	want := []Selection{{Primary: 1}, {Primary: 0}}
	if got := Retain([]Candidate{route, other}); !reflect.DeepEqual(got, want) {
		t.Fatalf("contract observations require independent exact dedup: got %+v, want %+v", got, want)
	}
}
