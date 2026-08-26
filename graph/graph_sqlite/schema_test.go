package graph_sqlite

import (
	"strings"
	"testing"
)

// TestEdgeSchemaStoresOriginWithoutDerivedConfidence verifies edge persistence keeps facts only.
func TestEdgeSchemaStoresOriginWithoutDerivedConfidence(t *testing.T) {
	start := strings.Index(schemaSQL, "CREATE TABLE IF NOT EXISTS edges (")
	if start < 0 {
		t.Fatal("edges table definition is missing")
	}
	remainder := schemaSQL[start:]
	end := strings.Index(remainder, "\n);\n\nCREATE INDEX IF NOT EXISTS edges_by_from")
	if end < 0 {
		t.Fatal("edges table definition is unterminated")
	}
	table := strings.ToLower(remainder[:end])
	if strings.Contains(table, "confidence") {
		t.Fatalf("edges table contains derived confidence column: %s", table)
	}
	if !strings.Contains(table, "origin") {
		t.Fatalf("edges table does not contain origin fact: %s", table)
	}
}
