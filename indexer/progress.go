package indexer

import "github.com/winezer0/codeindex/indexprogress"

// IndexProgress aliases the shared CodeIndex progress contract.
type IndexProgress = indexprogress.Event

func progressPublisher(config IndexConfig) *indexprogress.Publisher {
	if config.ProgressPublisher != nil {
		return config.ProgressPublisher
	}
	return indexprogress.NewPublisher(config.Progress)
}
