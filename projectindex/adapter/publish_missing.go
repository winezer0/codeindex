package adapter

import (
	"fmt"
	"os"
)

const publishMissingError = "graphindex: publish missing index: %w"

// publishMissing atomically publishes staged facts without replacing a concurrently published index.
func publishMissing(staged, path string) error {
	// Staging is in the destination directory; the link fails if another writer won admission.
	if err := os.Link(staged, path); err != nil {
		return fmt.Errorf(publishMissingError, err)
	}
	return nil
}
