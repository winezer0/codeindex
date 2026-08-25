package pipeline

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// PendingDataflowProcessor resolves one bounded batch and returns facts that remain unresolved.
type PendingDataflowProcessor func([]basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error)

// PendingDataflowStore bounds pending-fact memory while allowing resolver retries between passes.
type PendingDataflowStore interface {
	Append(context.Context, []basetypes.DataflowFact) error
	Process(context.Context, int, PendingDataflowProcessor) (int, error)
	HasPending() bool
	Reset() error
	Close() error
}
