package sast

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

// TestRegisterUsesProvidedRegistry verifies isolated SAST registration.
func TestRegisterUsesProvidedRegistry(t *testing.T) {
	registry := detector.NewRegistry()
	require.NoError(t, Register(registry))
	require.NotEmpty(t, registry.List())
	require.NotNil(t, registry.Lookup("py-eval-use"))
}

// TestRegisterRejectsNilRegistry verifies the explicit registration boundary.
func TestRegisterRejectsNilRegistry(t *testing.T) {
	require.Error(t, Register(nil))
}
