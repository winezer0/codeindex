package rules

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/others/astquery/detector"
)

// TestMain registers all rule categories for registry catalog tests.
func TestMain(m *testing.M) {
	if err := RegisterAll(detector.DefaultRegistry); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// TestRegisterAllUsesProvidedRegistry registers built-in rules without changing the target registry owner.
func TestRegisterAllUsesProvidedRegistry(t *testing.T) {
	registry := detector.NewRegistry()
	require.NoError(t, RegisterAll(registry))
	require.Greater(t, len(registry.List()), 100)
	require.Empty(t, detector.NewRegistry().List())
}

// TestRegisterAllRejectsNilRegistry validates the explicit registration boundary.
func TestRegisterAllRejectsNilRegistry(t *testing.T) {
	require.Error(t, RegisterAll(nil))
}
