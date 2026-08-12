package hygiene

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

// TestRegisterUsesProvidedRegistry verifies isolated hygiene registration.
func TestRegisterUsesProvidedRegistry(t *testing.T) {
	registry := detector.NewRegistry()
	require.NoError(t, Register(registry))
	detectors := registry.ByCategory(detector.CategoryHygiene)
	require.NotEmpty(t, detectors)
}

// TestRegisterRejectsNilRegistry verifies the explicit registration boundary.
func TestRegisterRejectsNilRegistry(t *testing.T) {
	require.Error(t, Register(nil))
}
