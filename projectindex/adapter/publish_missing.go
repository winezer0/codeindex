package adapter

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/winezer0/codeindex/indexprep"
)

const publishMissingError = "graphindex: publish missing index: %w"

// publishMissing atomically publishes staged facts without replacing a concurrently published index.
func publishMissing(staged, path string) error {
	if err := indexprep.ValidateArtifactReady(context.Background(), staged); err != nil {
		return err
	}
	if err := indexprep.ValidateArtifactReady(context.Background(), path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// Staging is in the destination directory; the link fails if another writer won admission.
	if err := os.Link(staged, path); err != nil {
		return fmt.Errorf(publishMissingError, err)
	}
	return nil
}
