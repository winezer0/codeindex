package shadow

import (
	"os"
	"strconv"
)

const (
	defaultMaxFileCount = 500000
	defaultDrainBatch   = 100000
	minDrainBatch       = 1000
	maxDrainBatch       = 1000000
)

// MaxFileCount returns the file threshold for using a shadow graph.
func MaxFileCount() int {
	if value, err := strconv.Atoi(os.Getenv("GORTEX_SHADOW_MAX_FILES")); err == nil && value > 0 {
		return value
	}
	return defaultMaxFileCount
}

// DrainBatch returns the bounded batch size used when publishing a shadow graph.
func DrainBatch() int {
	value, err := strconv.Atoi(os.Getenv("GORTEX_SHADOW_BATCH_SIZE"))
	if err != nil || value < minDrainBatch || value > maxDrainBatch {
		return defaultDrainBatch
	}
	return value
}
