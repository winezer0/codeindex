package indexer

import "testing"

// TestShadowDrainChunkSizePreservesDefault verifies the production default.
func TestShadowDrainChunkSizePreservesDefault(t *testing.T) {
	t.Setenv("GORTEX_SHADOW_BATCH_SIZE", "")
	if got := shadowDrainChunkSize(); got != defaultShadowDrainChunkSize {
		t.Fatalf("shadowDrainChunkSize() = %d, want %d", got, defaultShadowDrainChunkSize)
	}
}

// TestShadowDrainChunkSizeAcceptsBoundedOverride verifies experimental configuration.
func TestShadowDrainChunkSizeAcceptsBoundedOverride(t *testing.T) {
	for _, value := range []string{"10000", "50000", "100000"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("GORTEX_SHADOW_BATCH_SIZE", value)
			if got := shadowDrainChunkSize(); got == defaultShadowDrainChunkSize && value != "100000" {
				t.Fatalf("shadowDrainChunkSize() ignored %s", value)
			}
		})
	}
}

// TestShadowDrainChunkSizeRejectsInvalidOverride verifies invalid values are ignored.
func TestShadowDrainChunkSizeRejectsInvalidOverride(t *testing.T) {
	for _, value := range []string{"bad", "1", "1000001"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("GORTEX_SHADOW_BATCH_SIZE", value)
			if got := shadowDrainChunkSize(); got != defaultShadowDrainChunkSize {
				t.Fatalf("shadowDrainChunkSize() = %d for invalid %s", got, value)
			}
		})
	}
}
