package toolscontract

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRecordedEnvironmentPathIdentity(t *testing.T) {
	old, newer := os.Getenv("CODEINDEX_IDENTITY_OLD_SCAN"), os.Getenv("CODEINDEX_IDENTITY_NEW_SCAN")
	if old == "" || newer == "" {
		t.Skip("explicit recorded scans required")
	}
	type item struct {
		Rule     string          `json:"rule_id"`
		Type     string          `json:"type"`
		Location json.RawMessage `json:"location"`
		Evidence []struct {
			Path *GraphPath `json:"graph_path"`
		} `json:"evidence"`
	}
	read := func(p string) []item {
		t.Helper()
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		var r struct {
			Candidates struct {
				Candidates []item `json:"candidates"`
			} `json:"candidates"`
		}
		if e = json.Unmarshal(b, &r); e != nil {
			t.Fatal(e)
		}
		return r.Candidates.Candidates
	}
	key := func(x item) string {
		var location any
		if err := json.Unmarshal(x.Location, &location); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(location)
		if err != nil {
			t.Fatal(err)
		}
		return x.Rule + "|" + x.Type + "|" + string(b)
	}
	groups := map[string]map[string]bool{}
	for _, x := range read(old) {
		for _, e := range x.Evidence {
			if e.Path != nil {
				id, err := EvidencePathID(*e.Path)
				if err != nil {
					t.Fatal(err)
				}
				if groups[key(x)] == nil {
					groups[key(x)] = map[string]bool{}
				}
				groups[key(x)][id] = true
			}
		}
	}
	matched := 0
	for _, x := range read(newer) {
		for _, e := range x.Evidence {
			if e.Path != nil {
				id, err := EvidencePathID(*e.Path)
				if err != nil {
					t.Fatal(err)
				}
				if !groups[key(x)][id] {
					t.Fatalf("path identity differs for %s", key(x))
				}
				matched++
			}
		}
	}
	if matched == 0 {
		t.Fatal("no paths compared")
	}
	t.Logf("matched %d recorded path identities", matched)
}
