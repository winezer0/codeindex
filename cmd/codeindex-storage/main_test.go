package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRunRejectsMissingInput verifies collection never silently creates a database.
func TestRunRejectsMissingInput(t *testing.T) {
	require.Error(t, run(context.Background(), "", 0))
	require.Error(t, run(context.Background(), filepath.Join(t.TempDir(), "missing.sqlite"), 0))
}
