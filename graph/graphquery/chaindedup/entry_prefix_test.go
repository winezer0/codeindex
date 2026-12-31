package chaindedup

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// entryPrefixCandidates builds complete execution occurrences without external fixtures.
func entryPrefixCandidates() (EntryCandidate, EntryCandidate) {
	route := EntryCandidate{RootID: "route", RootKind: basetypes.KindContract, Canonical: true,
		BindingKey: "GET /exec@main.go:8", GroupKey: "execution", FilePath: "main.go", Line: 8,
		Nodes:       []string{"route", "handler", "child", "sink"},
		Edges:       []string{string(basetypes.EdgeRouteToHandler), string(basetypes.EdgeCalls), string(basetypes.EdgeCalls)},
		Occurrences: []string{"registration", "main.go:19:2:child", "child.go:8:2:sink"},
		StableKey:   "route", Confidence: 0.5}
	handler := EntryCandidate{RootID: "handler", RootKind: basetypes.KindFunction, GroupKey: "execution",
		Nodes: []string{"handler", "child", "sink"}, Edges: []string{string(basetypes.EdgeCalls), string(basetypes.EdgeCalls)},
		Occurrences: []string{"main.go:19:2:child", "child.go:8:2:sink"}, StableKey: "handler", Confidence: 1}
	return route, handler
}

// TestRetainEntriesAPIPrefix verifies route priority and conservative identity boundaries.
func TestRetainEntriesAPIPrefix(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*EntryCandidate, *EntryCandidate)
		merge  bool
	}{
		{"equivalent", func(*EntryCandidate, *EntryCandidate) {}, true},
		{"method", func(_ *EntryCandidate, c *EntryCandidate) { c.RootKind = basetypes.KindMethod }, true},
		{"closure", func(_ *EntryCandidate, c *EntryCandidate) { c.RootKind = basetypes.KindClosure }, true},
		{"interior callable suffix", func(_ *EntryCandidate, c *EntryCandidate) {
			c.RootID = "child"
			c.Nodes, c.Edges, c.Occurrences = c.Nodes[1:], c.Edges[1:], c.Occurrences[1:]
		}, true},
		{"query boundary", func(_ *EntryCandidate, c *EntryCandidate) { c.GroupKey = "another" }, false},
		{"unknown boundary", func(r *EntryCandidate, c *EntryCandidate) { r.GroupKey, c.GroupKey = "", "" }, false},
		{"different call site", func(_ *EntryCandidate, c *EntryCandidate) { c.Occurrences[0] = "main.go:20:2:child" }, false},
		{"unknown occurrence", func(_ *EntryCandidate, c *EntryCandidate) { c.Occurrences[0] = "" }, false},
		{"missing occurrences", func(_ *EntryCandidate, c *EntryCandidate) { c.Occurrences = nil }, false},
		{"branch", func(_ *EntryCandidate, c *EntryCandidate) { c.Nodes[1] = "interface" }, false},
		{"endpoint", func(_ *EntryCandidate, c *EntryCandidate) { c.Nodes[2] = "other sink" }, false},
		{"data source", func(_ *EntryCandidate, c *EntryCandidate) { c.RootKind = basetypes.KindLocal }, false},
		{"data flow", func(_ *EntryCandidate, c *EntryCandidate) { c.Edges[0] = string(basetypes.EdgeValueFlow) }, false},
		{"truncated route", func(r *EntryCandidate, _ *EntryCandidate) { r.Incomplete = true }, false},
		{"truncated suffix", func(_ *EntryCandidate, c *EntryCandidate) { c.Incomplete = true }, false},
		{"unresolved route", func(r *EntryCandidate, _ *EntryCandidate) { r.Canonical = false }, false},
		{"missing binding", func(r *EntryCandidate, _ *EntryCandidate) { r.BindingKey = "" }, false},
		{"invalid route shape", func(r *EntryCandidate, _ *EntryCandidate) { r.Nodes = r.Nodes[:2] }, false},
		{"invalid suffix shape", func(_ *EntryCandidate, c *EntryCandidate) { c.Nodes = c.Nodes[:1] }, false},
		{"unknown route occurrence", func(r *EntryCandidate, _ *EntryCandidate) { r.Occurrences = nil }, false},
		{"recursive suffix", func(_ *EntryCandidate, c *EntryCandidate) {
			c.Nodes = []string{"handler", "child", "child", "sink"}
			c.Edges = append(c.Edges, string(basetypes.EdgeCalls))
			c.Occurrences = append(c.Occurrences, "recursive")
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			route, handler := entryPrefixCandidates()
			test.change(&route, &handler)
			for _, reverse := range []bool{false, true} {
				inputs := []EntryCandidate{handler, route}
				primary, alternative := 1, 0
				if reverse {
					inputs = []EntryCandidate{route, handler}
					primary, alternative = 0, 1
				}
				got := retainEntries(inputs)
				if test.merge {
					want := []EntrySelection{{Primary: primary, Alternatives: []int{alternative}}}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("retainEntries() = %+v, want %+v", got, want)
					}
				} else if len(got) != 2 || len(got[0].Alternatives) != 0 || len(got[1].Alternatives) != 0 {
					t.Fatalf("independent paths changed: %+v", got)
				}
			}
		})
	}
}

// TestRetainEntriesSharedHandlerDoesNotChooseArbitraryRoute preserves ambiguous registrations.
func TestRetainEntriesSharedHandlerDoesNotChooseArbitraryRoute(t *testing.T) {
	route, handler := entryPrefixCandidates()
	other := route
	other.BindingKey, other.StableKey = "POST /other@main.go:9", "other"
	want := []EntrySelection{{Primary: 1}, {Primary: 2}, {Primary: 0}}
	if got := retainEntries([]EntryCandidate{route, handler, other}); !reflect.DeepEqual(got, want) {
		t.Fatalf("retainEntries() = %+v, want %+v", got, want)
	}
}

// TestRetainEntriesAliasBeforeSuffix removes entry aliases before checking route ownership.
func TestRetainEntriesAliasBeforeSuffix(t *testing.T) {
	route, handler := entryPrefixCandidates()
	event := route
	event.RootKind, event.Canonical, event.StableKey = basetypes.KindEvent, false, "event"
	event.Nodes = append([]string(nil), route.Nodes...)
	event.Nodes[0] = "event"
	want := []EntrySelection{{Primary: 2, Alternatives: []int{0, 1}}}
	if got := retainEntries([]EntryCandidate{handler, event, route}); !reflect.DeepEqual(got, want) {
		t.Fatalf("retainEntries() = %+v, want %+v", got, want)
	}
}

// TestEntryPreferenceOrder checks that priority never falls back to shorter high confidence paths.
func TestEntryPreferenceOrder(t *testing.T) {
	route, handler := entryPrefixCandidates()
	longer := handler
	longer.Edges = append(append([]string(nil), handler.Edges...), string(basetypes.EdgeCalls))
	longer.Confidence = 0.1
	if !preferredEntry(route, longer) || !preferredEntry(longer, handler) {
		t.Fatal("API and length priority changed")
	}
	stronger := handler
	stronger.Confidence = 2
	if !preferredEntry(stronger, handler) {
		t.Fatal("confidence tie breaker changed")
	}
	stable := handler
	stable.StableKey = "a"
	if !preferredEntry(stable, handler) {
		t.Fatal("stable ordering changed")
	}
}

// TestRetainEntriesDoesNotBroadenLegacyContractComparison preserves occurrence-sensitive consumers.
func TestRetainEntriesDoesNotBroadenLegacyContractComparison(t *testing.T) {
	route, _ := entryPrefixCandidates()
	other := route
	other.StableKey = "other"
	other.Occurrences = nil
	route.Occurrences = nil
	want := []EntrySelection{{Primary: 1}, {Primary: 0}}
	if got := retainEntries([]EntryCandidate{route, other}); !reflect.DeepEqual(got, want) {
		t.Fatalf("contract observations require independent exact dedup: got %+v, want %+v", got, want)
	}
}
