package astquery

import (
	"os"
	"testing"

	"github.com/winezer0/codeindex/others/astquery/detector"
	"github.com/winezer0/codeindex/others/astquery/rules"
)

// TestMain registers built-in rules for cross-package integration tests.
func TestMain(m *testing.M) {
	if err := rules.RegisterAll(detector.DefaultRegistry); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
