package queryserv

import (
	"context"
	"os"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestHotspotExistingIndexComparison inspects an explicitly selected existing database read-only.
func TestHotspotExistingIndexComparison(t *testing.T) {
	path := os.Getenv("CODEINDEX_HOTSPOT_VERIFY_INDEX")
	if path == "" {
		t.Skip("existing-index comparison requires CODEINDEX_HOTSPOT_VERIFY_INDEX")
	}
	store, err := graph_sqlite.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service, err := NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	all, err := service.RiskHotspots(ctx, toolscontract.RiskHotspotsRequest{IncludeExternal: true, PageSize: 500})
	if err != nil {
		t.Fatal(err)
	}
	local, err := service.RiskHotspots(ctx, toolscontract.RiskHotspotsRequest{PageSize: 500})
	if err != nil {
		t.Fatal(err)
	}
	scores := map[string]float64{}
	for _, item := range all.Hotspots {
		scores[item.Node.ID] = item.Score
	}
	for _, item := range local.Hotspots {
		if item.External {
			t.Fatalf("external candidate: %+v", item)
		}
		if score, ok := scores[item.Node.ID]; ok && score != item.Score {
			t.Fatalf("score changed for %s", item.Node.ID)
		}
	}
	for _, result := range []struct {
		name  string
		items []toolscontract.RiskHotspot
		total int
	}{{"before", all.Hotspots, all.Total}, {"after", local.Hotspots, local.Total}} {
		var names []string
		external := 0
		for i, item := range result.items {
			if i < 25 && item.External {
				external++
			}
			if i < 5 {
				names = append(names, item.Node.QualName)
			}
		}
		t.Logf("%s total=%d top25_external=%d top5=%v", result.name, result.total, external, names)
	}
}
