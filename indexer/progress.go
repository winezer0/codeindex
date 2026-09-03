package indexer

import "time"

// IndexProgress describes the current state of one indexing phase.
type IndexProgress struct {
	Phase     string
	Completed int
	Total     int
	Workers   int
	Elapsed   time.Duration
}

// reportProgress sends an indexing progress event to an optional caller callback.
func (idx *Indexer) reportProgress(progress IndexProgress) {
	if idx.config.Progress != nil {
		idx.config.Progress(progress)
	}
}
