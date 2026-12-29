// Package textsearch provides bounded, deterministic repository text search.
package textsearch

import "context"

// MatchMode controls whether patterns are evaluated per line or per file.
type MatchMode string

const (
	MatchLine      MatchMode = "line"
	MatchWholeFile MatchMode = "whole_file"
)

// EmissionMode controls result granularity.
type EmissionMode string

const (
	EmitPerLine       EmissionMode = "per_line"
	EmitPerOccurrence EmissionMode = "per_occurrence"
)

// ErrorPolicy controls recoverable file error handling.
type ErrorPolicy string

const (
	ErrorStrict  ErrorPolicy = "strict"
	ErrorPartial ErrorPolicy = "partial"
)

// Pattern is one independently identified regular expression.
type Pattern struct {
	ID              string
	Expression      string
	CaseInsensitive bool
	Extensions      []string
	AllowedFiles    []string // Repository-root-relative files, independent of Plan.Path.
	AllowedPrefixes []string // Repository-root-relative prefixes, independent of Plan.Path.
}

// FilePolicy controls repository discovery and content normalization.
type FilePolicy struct {
	Glob              string
	ExcludedDirs      []string
	SkipSymlinks      bool
	SkipBinary        bool
	NormalizeNewlines bool
}

// Budget bounds filesystem and matching work.
type Budget struct {
	MaxFiles             int
	MaxFileBytes         int64
	MaxTotalBytes        int64
	MaxMatches           int
	MaxMatchesPerFile    int
	MaxMatchesPerPattern int
	MaxPatternChecks     int64
	Workers              int
	QueueSize            int
}

// SourceFile is one caller-frozen root-relative input file.
type SourceFile struct {
	Path   string
	Size   int64
	Digest string
}

// Plan is an immutable text-search request.
type Plan struct {
	Root     string
	Path     string
	Patterns []Pattern
	Files    []SourceFile
	Policy   FilePolicy
	Budget   Budget
	Mode     MatchMode
	Emission EmissionMode
	Errors   ErrorPolicy
}

// Match is one deterministic text match. Lines and columns are one-based;
// byte offsets are zero-based and refer to the original source snapshot.
type Match struct {
	PatternID   string
	FilePath    string // Slash-separated path relative to Plan.Root, independent of Plan.Path.
	StartByte   int    // Zero-based byte offset in the original source snapshot, inclusive.
	EndByte     int    // Zero-based byte offset in the original source snapshot, exclusive.
	StartLine   int    // One-based source line.
	EndLine     int    // One-based line of the exclusive end position.
	StartColumn int    // One-based UTF-8 byte column.
	EndColumn   int    // One-based UTF-8 byte column of the exclusive end position.
	MatchedText string
	LineText    string
	ContextText string
}

// Issue describes one recoverable incomplete-search condition.
type Issue struct {
	Code       string
	FilePath   string
	PatternIDs []string
	Reason     string
}

// Diagnostics describes bounded or incomplete execution.
type Diagnostics struct {
	Truncated           bool
	Reasons             []string
	ScannedFiles        int
	ScannedBytes        int64
	PatternChecks       int64
	PatternScannedFiles map[string]int
	SkippedFiles        int
	FailedFiles         int
	Issues              []Issue
}

// Result contains collected matches and execution diagnostics.
type Result struct {
	Matches     []Match
	Diagnostics Diagnostics
}

// MatchSink consumes ordered matches.
type MatchSink interface {
	Accept(context.Context, Match) error
}

// Options supplies conservative engine defaults.
type Options struct {
	Budget Budget
}
