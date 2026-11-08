package rule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func catalogTestRule(id, name string) Rule {
	return Rule{Verify: "data", ID: id, Name: name, Description: "example", Severity: SeverityHigh, Category: "test", Mode: ModeNone, Locate: LocateCode, Sinks: []string{"secret"}}
}

func TestFileCatalogStoresAndMovesUserRule(t *testing.T) {
	root := t.TempDir()
	catalog := NewFileCatalog(root)
	current := catalogTestRule("example", "example")
	entry, err := catalog.Save(current, "")
	if err != nil || entry.Origin != "user" || entry.Revision == "" {
		t.Fatalf("create: %+v, %v", entry, err)
	}
	if entry.Rule.CreatedAt == "" || entry.Rule.UpdatedAt != entry.Rule.CreatedAt {
		t.Fatalf("initial timestamps: %+v", entry.Rule)
	}
	stored, err := os.ReadFile(filepath.Join(root, "any", "example.yaml"))
	if err != nil || !strings.Contains(string(stored), "created_at:") || !strings.Contains(string(stored), "updated_at:") {
		t.Fatalf("stored timestamps: %s, %v", stored, err)
	}
	createdAt := entry.Rule.CreatedAt
	for _, languages := range [][]string{{"go"}, {"go", "python"}} {
		current.Languages = languages
		entry, err = catalog.Save(current, entry.Revision)
		if err != nil {
			t.Fatal(err)
		}
		if entry.Rule.CreatedAt != createdAt || entry.Rule.UpdatedAt == "" {
			t.Fatalf("updated timestamps: %+v", entry.Rule)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "multi", "example.yaml")); err != nil {
		t.Fatal(err)
	}
	for _, bucket := range []string{"any", "go"} {
		if _, err := os.Stat(filepath.Join(root, bucket, "example.yaml")); !os.IsNotExist(err) {
			t.Fatalf("stale %s file: %v", bucket, err)
		}
	}
	loaded, err := catalog.Load()
	if err != nil || len(loaded.Rules) != 1 || len(loaded.Rules[0].Languages) != 2 {
		t.Fatalf("load: %+v, %v", loaded, err)
	}
	if _, err := catalog.Save(current, "stale"); err == nil {
		t.Fatal("expected revision conflict")
	}
	if err := catalog.Delete(current.ID, "stale"); err == nil {
		t.Fatal("expected delete revision conflict")
	}
	if err := catalog.Delete(current.ID, entry.Revision); err != nil {
		t.Fatal(err)
	}
	entries, err := catalog.List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("delete: %+v, %v", entries, err)
	}
}

func TestFileCatalogUsesFileTimeForLegacyRule(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "any", "legacy.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte("rules:\n  - id: legacy\n    name: legacy\n    description: legacy\n    severity: high\n    category: test\n    match: direct\n    verify: data\n    locate: CODE\n    sinks: [secret]\n")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	modified := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	catalog := NewFileCatalog(root)
	entries, err := catalog.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("list: %+v, %v", entries, err)
	}
	want := modified.Format(time.RFC3339)
	if entries[0].Rule.CreatedAt != want || entries[0].Rule.UpdatedAt != want {
		t.Fatalf("legacy timestamps: %+v", entries[0].Rule)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || string(unchanged) != string(data) {
		t.Fatalf("legacy rule changed during list: %s, %v", unchanged, err)
	}
	updated, err := catalog.Save(entries[0].Rule, entries[0].Revision)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Rule.CreatedAt != want || updated.Rule.UpdatedAt == want {
		t.Fatalf("saved timestamps: %+v", updated.Rule)
	}
}

func TestFileCatalogRejectsInvalidIDAndDuplicateName(t *testing.T) {
	catalog := NewFileCatalog(t.TempDir())
	if _, err := catalog.Save(catalogTestRule("../escape", "different"), ""); err == nil {
		t.Fatal("expected invalid ID")
	}
	if _, err := catalog.Save(catalogTestRule("first", "example"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Save(catalogTestRule("second", "example"), ""); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate name: %v", err)
	}
}
