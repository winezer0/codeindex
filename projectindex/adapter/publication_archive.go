package adapter

import (
	"context"
	"errors"
	"os"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexprep"
)

// publishIndex replaces the sealed graph and carries the full current archive into the same database.
func publishIndex(ctx context.Context, staged, target string) error {
	return graph_sqlite.WithIndexFileGuard(ctx, target, func() error {
		if err := restoreInterruptedIndexPublication(ctx, target); err != nil {
			return err
		}
		if err := indexprep.ValidateArtifactReady(ctx, staged); err != nil {
			return err
		}
		if _, err := os.Stat(target); err == nil {
			if err := graph_sqlite.CheckpointPublishedArchive(ctx, target); err != nil {
				return err
			}
			if err := indexprep.ValidateArtifactReady(ctx, target); err != nil {
				return err
			}
			if err := graph_sqlite.CarryPathArchive(ctx, target, staged); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return replaceAtomically(staged, target)
	})
}

// publishNewIndex coordinates exclusive creation with path writers and replacement.
func publishNewIndex(ctx context.Context, staged, target string) error {
	return graph_sqlite.WithIndexFileGuard(ctx, target, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := restoreInterruptedIndexPublication(ctx, target); err != nil {
			return err
		}
		return publishMissing(staged, target)
	})
}

// restoreInterruptedIndexPublication restores the previously published file if replacement stopped between renames.
func restoreInterruptedIndexPublication(ctx context.Context, target string) error {
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	backup := target + previousIndexSuffix
	if err := indexprep.ValidateArtifactReady(ctx, backup); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return os.Rename(backup, target)
}
