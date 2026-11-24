// Package indexer implements a code function analysis indexer built on internal tooling.
// Main features: code function/method/call relationship indexing, Coverage domain extraction, Contract extraction,
// incremental indexing, crash-isolated parsing, Trigram/vector search support.
// Does not include clones (code clone detection) functionality.
package indexer

import (
	"log/slog"
	"time"

	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
)

// recordParseFailure records a file-level parser or persistence failure.
func (idx *Indexer) recordParseFailure(res *IndexResult, relPath, language string, result *basetypes.ExtractionResult, err error) {
	if res == nil || err == nil {
		return
	}
	quality := basetypes.FileQualitySummary{}
	if result != nil {
		quality = result.Quality
	}
	quality = failedFileQuality(relPath, language, quality, identityFailureDiagnostic(err), err)
	if idx.logger != nil {
		idx.logger.Error("source file parsing failed", slog.String("file", relPath), slog.String("language", language), slog.Any("error", err))
	}
	idx.updateIndexResult(func() {
		res.FailedFiles = append(res.FailedFiles, relPath)
		res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
		res.Quality.AddFile(quality)
	})
}

// updateIndexResult serially merges indexing statistics from parallel file tasks.
func (idx *Indexer) updateIndexResult(update func()) {
	idx.resultMu.Lock()
	defer idx.resultMu.Unlock()
	update()
}

// ScopeRepairStats classifies parser output normalized at the indexer graph
// boundary.
type ScopeRepairStats struct {
	Nodes   int `json:"nodes,omitempty"`
	Edges   int `json:"edges,omitempty"`
	Targets int `json:"targets,omitempty"`
	Paths   int `json:"paths,omitempty"`
}

// PendingDataflowEvidence describes one unresolved fact retained for diagnostics.
type PendingDataflowEvidence struct {
	Kind       basetypes.EdgeKind `json:"kind"`
	SourceKey  string             `json:"source_key"`
	TargetID   string             `json:"target_id"`
	SourceFile string             `json:"source_file"`
	Line       int                `json:"line"`
	Reason     string             `json:"reason"`
}

const maxQualityDiagnosticSamples = 50

// QualityDiagnosticSample preserves a bounded file-level diagnostic example.
type QualityDiagnosticSample struct {
	FilePath string                    `json:"file_path"`
	Language string                    `json:"language,omitempty"`
	Status   basetypes.StageStatus     `json:"status"`
	Detail   basetypes.StageDiagnostic `json:"detail"`
}

// QualitySummary aggregates parser completeness without retaining every file report.
type QualitySummary struct {
	FileStatuses          map[basetypes.StageStatus]int                       `json:"file_statuses,omitempty"`
	StageStatuses         map[basetypes.StageID]map[basetypes.StageStatus]int `json:"stage_statuses,omitempty"`
	LanguageStatuses      map[string]map[basetypes.StageStatus]int            `json:"language_statuses,omitempty"`
	DiagnosticCounts      map[string]int                                      `json:"diagnostic_counts,omitempty"`
	UnsupportedConstructs map[string]int                                      `json:"unsupported_constructs,omitempty"`
	TruncatedFiles        int                                                 `json:"truncated_files,omitempty"`
	DiagnosticSamples     []QualityDiagnosticSample                           `json:"diagnostic_samples,omitempty"`
}

// AddFile merges one file quality report into the bounded aggregate.
func (s *QualitySummary) AddFile(summary basetypes.FileQualitySummary) {
	if s == nil {
		return
	}
	summary.Finalize()
	ensureQualityMaps(s)
	s.FileStatuses[summary.OverallStatus]++
	languageStatuses := s.LanguageStatuses[summary.Language]
	if languageStatuses == nil {
		languageStatuses = make(map[basetypes.StageStatus]int)
		s.LanguageStatuses[summary.Language] = languageStatuses
	}
	languageStatuses[summary.OverallStatus]++
	if summary.Truncated {
		s.TruncatedFiles++
	}
	for _, report := range summary.StageReports {
		statuses := s.StageStatuses[report.Stage]
		if statuses == nil {
			statuses = make(map[basetypes.StageStatus]int)
			s.StageStatuses[report.Stage] = statuses
		}
		statuses[report.Status]++
	}
	for _, construct := range summary.UnsupportedConstructs {
		s.UnsupportedConstructs[construct]++
	}
	for _, diagnostic := range summary.Diagnostics {
		count := diagnostic.Count
		if count <= 0 {
			count = 1
		}
		s.DiagnosticCounts[diagnostic.Code] += count
		if len(s.DiagnosticSamples) >= maxQualityDiagnosticSamples {
			continue
		}
		if diagnostic.FilePath == "" {
			diagnostic.FilePath = summary.FilePath
		}
		s.DiagnosticSamples = append(s.DiagnosticSamples, QualityDiagnosticSample{
			FilePath: summary.FilePath, Language: summary.Language, Status: summary.OverallStatus, Detail: diagnostic,
		})
	}
}

// Merge combines another aggregate while preserving the diagnostic sample bound.
func (s *QualitySummary) Merge(other QualitySummary) {
	if s == nil {
		return
	}
	ensureQualityMaps(s)
	mergeQualityCounts(s.FileStatuses, other.FileStatuses)
	mergeQualityCounts(s.DiagnosticCounts, other.DiagnosticCounts)
	mergeQualityCounts(s.UnsupportedConstructs, other.UnsupportedConstructs)
	s.TruncatedFiles += other.TruncatedFiles
	for language, counts := range other.LanguageStatuses {
		if s.LanguageStatuses[language] == nil {
			s.LanguageStatuses[language] = make(map[basetypes.StageStatus]int)
		}
		mergeQualityCounts(s.LanguageStatuses[language], counts)
	}
	for stage, counts := range other.StageStatuses {
		if s.StageStatuses[stage] == nil {
			s.StageStatuses[stage] = make(map[basetypes.StageStatus]int)
		}
		mergeQualityCounts(s.StageStatuses[stage], counts)
	}
	remaining := maxQualityDiagnosticSamples - len(s.DiagnosticSamples)
	if remaining > len(other.DiagnosticSamples) {
		remaining = len(other.DiagnosticSamples)
	}
	if remaining > 0 {
		s.DiagnosticSamples = append(s.DiagnosticSamples, other.DiagnosticSamples[:remaining]...)
	}
}
func ensureQualityMaps(summary *QualitySummary) {
	if summary.FileStatuses == nil {
		summary.FileStatuses = make(map[basetypes.StageStatus]int)
	}
	if summary.StageStatuses == nil {
		summary.StageStatuses = make(map[basetypes.StageID]map[basetypes.StageStatus]int)
	}
	if summary.LanguageStatuses == nil {
		summary.LanguageStatuses = make(map[string]map[basetypes.StageStatus]int)
	}
	if summary.DiagnosticCounts == nil {
		summary.DiagnosticCounts = make(map[string]int)
	}
	if summary.UnsupportedConstructs == nil {
		summary.UnsupportedConstructs = make(map[string]int)
	}
}
func mergeQualityCounts[K comparable](target map[K]int, source map[K]int) {
	for key, count := range source {
		target[key] += count
	}
}
func (s ScopeRepairStats) Total() int { return s.Nodes + s.Edges + s.Targets + s.Paths }
func (s *ScopeRepairStats) Add(other ScopeRepairStats) {
	if s == nil {
		return
	}
	s.Nodes += other.Nodes
	s.Edges += other.Edges
	s.Targets += other.Targets
	s.Paths += other.Paths
}

// IndexResult records the complete result of an indexing operation.
type IndexResult struct {
	// NodeCount is the total number of nodes generated by this index run.
	NodeCount int `json:"node_count"`
	// EdgeCount is the total number of edges generated by this index run.
	EdgeCount int `json:"edge_count"`
	// FileCount is the total number of language files detected by this index run (including skipped files).
	FileCount int `json:"file_count"`
	// StaleFileCount is the number of files actually re-indexed in an incremental index; 0 for full indexes.
	StaleFileCount int `json:"stale_file_count,omitempty"`
	// FailedFiles records the list of file paths whose parsing failed even after retries.
	// These files' mtime is not recorded, so they will be retried on the next incremental index.
	FailedFiles []string `json:"failed_files,omitempty"`
	// QuarantinedFiles is the number of files quarantined by parser crash isolation (crashpool).
	// Only populated when crash isolation is enabled.
	QuarantinedFiles int `json:"quarantined_files,omitempty"`
	// SkippedFiles is the number of files skipped due to exceeding MaxFileSize or MaxExtractMillis.
	SkippedFiles int `json:"skipped_files,omitempty"`
	// Quality summarizes file and parser stage completeness for this index run.
	Quality QualitySummary `json:"quality"`
	// DeletedFileCount is the number of files evicted (deleted on disk) in an incremental index; 0 for full indexes.
	DeletedFileCount int `json:"deleted_file_count,omitempty"`
	// ContextContractRebuilt indicates that stale identity metadata triggered a full repository rebuild.
	ContextContractRebuilt bool `json:"context_contract_rebuilt,omitempty"`
	// ScopeRepairStats classifies repairs for graph-boundary observability.
	ScopeRepairStats ScopeRepairStats `json:"scope_repairs,omitempty"`
	// DurationMs is the duration of this indexing operation in milliseconds.
	DurationMs int64 `json:"duration_ms"`
	// Errors records detailed error information for each failed file.
	Errors []IndexError `json:"errors,omitempty"`
	// RepoPrefix is the repository prefix (populated in multi-repo mode, empty in single-repo mode).
	RepoPrefix string `json:"repo_prefix,omitempty"`
	// Resolution summarizes the resolution status, sources, and confidence stratification for non-import relationships.
	Resolution resolver.ResolutionReport `json:"resolution"`
	// ResolverPassCount is the number of resolver passes completed by this index run.
	ResolverPassCount int `json:"resolver_pass_count,omitempty"`
	// ResolverRun contains invocation metrics distinct from the final graph quality report.
	ResolverRun resolver.ResolutionMetrics `json:"resolver_run"`
	// ResolverPipelineDuration is the total Phase 3 pipeline wall-clock duration.
	ResolverPipelineDuration time.Duration `json:"resolver_pipeline_duration"`
	// ContractMatchCount is the number of contract provider-consumer matches committed by this index run.
	ContractMatchCount int `json:"contract_match_count,omitempty"`
	// ContractCrossRepoMatchCount is the number of cross-repository contract matches committed by this index run.
	ContractCrossRepoMatchCount int `json:"contract_cross_repo_match_count,omitempty"`
	// UnresolvedDataflowFacts counts source facts that could not be safely materialized.
	UnresolvedDataflowFacts int `json:"unresolved_dataflow_facts,omitempty"`
	// UnresolvedDataflowEvidence contains a bounded diagnostic sample of those facts.
	UnresolvedDataflowEvidence []PendingDataflowEvidence `json:"unresolved_dataflow_evidence,omitempty"`
}

// EdgeSanityViolated reports an "edge-less" anomaly:
// returns true when the index observed source files and extracted symbol nodes but produced zero edges.
// Even a single-function file produces containing edges, so real repositories only trigger this check on total extraction failure.
func (r *IndexResult) EdgeSanityViolated() bool {
	return r != nil && r.FileCount > 0 && r.NodeCount > 0 && r.EdgeCount == 0
}

// IndexError records parsing failure information for a single file.
type IndexError struct {
	FilePath string `json:"file_path"`
	Error    string `json:"error"`
}
