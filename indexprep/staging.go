package indexprep

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
)

// StagingMode identifies output ownership separately from incremental/full indexing.
type StagingMode string

const (
	// StagingNone retains ordinary online maintenance during indexing.
	StagingNone StagingMode = ""
	// StagingNew exclusively creates a new unpublished artifact.
	StagingNew StagingMode = "new"
	// StagingCopied updates a private copy without enabling new-index deferral.
	StagingCopied         StagingMode = "copied"
	stagingModeError                  = "indexprep: invalid staging mode"
	artifactNotReadyError             = "indexprep: artifact is not ready for publication: %s"
	stagingSidecarError               = "indexprep: staged destination already has a sidecar: %s"
)

// validateStaging rejects invalid ownership before opening or copying a database.
func validateStaging(mode StagingMode, update bool) error {
	if mode == StagingNew && update {
		return errors.New(privateStagingUpdateError)
	}
	if mode == StagingCopied && !update {
		return errors.New(stagingModeError)
	}
	if mode != StagingNone && mode != StagingNew && mode != StagingCopied {
		return errors.New(stagingModeError)
	}
	return nil
}

// stagingPurpose maps the preparation-owned file lifetime to backend maintenance policy.
func stagingPurpose(mode StagingMode) graph_sqlite.StorePurpose {
	if mode == StagingNone {
		return graph_sqlite.StoreOnline
	}
	return graph_sqlite.StoreArtifact
}

// ValidateArtifactReady verifies a caller-owned, closed artifact before copying or publishing it.
// This is not a replacement for analysis-contract validation or a snapshot API for live writers.
func ValidateArtifactReady(ctx context.Context, path string) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		info, err := os.Stat(path + suffix)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil && info.Size() != 0 {
			return fmt.Errorf(artifactNotReadyError, path+suffix)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf(artifactNotReadyError, path)
	}
	return ctx.Err()
}
