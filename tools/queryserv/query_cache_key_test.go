package queryserv

import "testing"

// TestQueryCacheKeyPreservesSelectors keeps scope, query text and list order exact.
func TestQueryCacheKeyPreservesSelectors(t *testing.T) {
	type request struct {
		Query string   `json:"query"`
		Repo  string   `json:"repo_prefix"`
		Kinds []string `json:"edge_kinds"`
	}
	first, err := queryCacheKey("symbols", request{Query: "Run", Repo: "repo", Kinds: []string{"calls", "spawns"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []request{
		{Query: " Run ", Repo: "repo", Kinds: []string{"calls", "spawns"}},
		{Query: "Run", Repo: " repo ", Kinds: []string{"calls", "spawns"}},
		{Query: "Run", Repo: "repo", Kinds: []string{"spawns", "calls"}},
	} {
		other, err := queryCacheKey("symbols", value)
		if err != nil || first == other {
			t.Fatalf("distinct inputs aliased: %q / %q, error=%v", first, other, err)
		}
	}
	left, err := queryCacheKey("map", map[string]int{"a": 1, "b": 2})
	if err != nil {
		t.Fatal(err)
	}
	right, err := queryCacheKey("map", map[string]int{"b": 2, "a": 1})
	if err != nil || left != right {
		t.Fatalf("map encoding is not canonical: %q / %q", left, right)
	}
}

// TestQueryCacheKeyPreservesLargeBudgets prevents float normalization from aliasing distinct requests.
func TestQueryCacheKeyPreservesLargeBudgets(t *testing.T) {
	first, err := queryCacheKey("query", struct {
		Budget int64 `json:"budget"`
	}{9007199254740992})
	if err != nil {
		t.Fatal(err)
	}
	second, err := queryCacheKey("query", struct {
		Budget int64 `json:"budget"`
	}{9007199254740993})
	if err != nil {
		t.Fatal(err)
	}
	if first != "query\x00{\"budget\":9007199254740992}" || second != "query\x00{\"budget\":9007199254740993}" {
		t.Fatalf("keys lost integer precision: %q / %q", first, second)
	}
}
