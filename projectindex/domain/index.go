// Package domain defines graph-index lifecycle values.
package domain

import "errors"

// Action describes how an index became available.
type Action string

const (
	// ActionGenerated means a new index was created.
	ActionGenerated Action = "generated"
	// ActionReused means an existing index was reused.
	ActionReused Action = "reused"
)

// PreparationError retains a native indexer's file-specific diagnostic at the application boundary.
type PreparationError struct {
	FilePath string `json:"file_path"`
	Error    string `json:"error"`
}

// PreparationDiagnostics describes an observed build; absence means no build was observed.
// It does not claim that a reused index or every query has complete source coverage.
type PreparationDiagnostics struct {
	Files            int                     `json:"files"`
	Nodes            int                     `json:"nodes"`
	Edges            int                     `json:"edges"`
	Languages        map[string]int          `json:"languages,omitempty"`
	FailedFiles      []string                `json:"failed_files,omitempty"`
	QuarantinedFiles int                     `json:"quarantined_files,omitempty"`
	SkippedFiles     int                     `json:"skipped_files,omitempty"`
	Errors           []PreparationError      `json:"errors,omitempty"`
	Worker           *PreparationWorkerUsage `json:"worker,omitempty"`
}

// PreparationWorkerUsage distinguishes job-wide committed-memory limits from Go heap and working set.
type PreparationWorkerUsage struct {
	Isolated               bool   `json:"isolated"`
	CPUPercent             uint32 `json:"cpu_percent,omitempty"`
	MemoryCommitLimitBytes uint64 `json:"memory_commit_limit_bytes,omitempty"`
	GoMemorySoftLimitBytes int64  `json:"go_memory_soft_limit_bytes,omitempty"`
	PeakJobCommitBytes     uint64 `json:"peak_job_commit_bytes,omitempty"`
}

// Incomplete reports recorded extraction loss without changing candidate-review acceptance.
func (d PreparationDiagnostics) Incomplete() bool {
	return len(d.FailedFiles) != 0 || d.QuarantinedFiles != 0 || d.SkippedFiles != 0 || len(d.Errors) != 0
}

// ErrRebuildRequired authorizes a full rebuild after an explicitly classified incremental failure.
var ErrRebuildRequired = errors.New("graphindex: full rebuild required")
