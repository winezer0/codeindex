package indexer

import (
	"testing"

	"github.com/winezer0/codeindex/indexer/internal/shadow"
)

// TestShadowDrainChunkSizePreservesDefault verifies the production default.
func TestShadowDrainChunkSizePreservesDefault(t *testing.T) {
	t.Setenv("GORTEX_SHADOW_BATCH_SIZE", "")
	if got := shadow.DrainBatch(); got != 100000 {
		t.Fatalf("shadow.DrainBatch() = %d, want %d", got, 100000)
	}
}

// TestShadowDrainChunkSizeAcceptsBoundedOverride verifies experimental configuration.
func TestShadowDrainChunkSizeAcceptsBoundedOverride(t *testing.T) {
	for _, value := range []string{"10000", "50000", "100000"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("GORTEX_SHADOW_BATCH_SIZE", value)
			if got := shadow.DrainBatch(); got == 100000 && value != "100000" {
				t.Fatalf("shadow.DrainBatch() ignored %s", value)
			}
		})
	}
}

// TestShadowDrainChunkSizeRejectsInvalidOverride verifies invalid values are ignored.
func TestShadowDrainChunkSizeRejectsInvalidOverride(t *testing.T) {
	for _, value := range []string{"bad", "1", "1000001"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("GORTEX_SHADOW_BATCH_SIZE", value)
			if got := shadow.DrainBatch(); got != 100000 {
				t.Fatalf("shadow.DrainBatch() = %d for invalid %s", got, value)
			}
		})
	}
}
