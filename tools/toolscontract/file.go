package toolscontract

// ReadFileRequest identifies a bounded source file read.
// Public line fields are one-based and inclusive; Context and MaxLines are host-only bounds.
type ReadFileRequest struct {
	FilePath     string   `json:"file_path"`
	StartLine    int      `json:"start_line,omitempty"` // One-based target line; values below one select line one.
	EndLine      int      `json:"end_line,omitempty"`   // One-based inclusive target line; zero requests a bounded page.
	Context      int      `json:"context,omitempty"`    // Internal host context; not exposed in the AI schema.
	MaxLines     int      `json:"max_lines,omitempty"`  // Internal host bound; never exceeds the service limit.
	AllowedPaths []string `json:"allowed_paths,omitempty"`
	// IncludeLineNumbers requests AI-facing source presentation with original line numbers.
	// Nil preserves the raw source representation for internal callers.
	IncludeLineNumbers *bool `json:"line_numbers,omitempty"`
}

// ReadFileResult contains source text and its bounded line range.
// StartLine/EndLine describe returned lines, while Target* describe the requested range.
type ReadFileResult struct {
	// SnapshotDigest identifies the complete original file before paging or line-number rendering.
	// Host adapters retain it for snapshot checks and omit it from model-facing source views.
	SnapshotDigest  string `json:"snapshot_digest,omitempty"`
	FilePath        string `json:"file_path"`
	Content         string `json:"content"`
	StartLine       int    `json:"start_line"`
	EndLine         int    `json:"end_line"`
	TargetStartLine int    `json:"target_start_line,omitempty"`
	TargetEndLine   int    `json:"target_end_line,omitempty"`
	TotalLines      int    `json:"total_lines"`
	Truncated       bool   `json:"truncated"`
	NextStartLine   int    `json:"next_start_line,omitempty"`
}

// FileInfo describes one repository entry.
type FileInfo struct {
	Path       string `json:"path"`
	IsDir      bool   `json:"is_dir"`
	Size       int64  `json:"size"`
	ModifiedAt string `json:"modified_at,omitempty"`
}

// GlobFilesRequest identifies a bounded file-name glob query.
type GlobFilesRequest struct {
	Path         string   `json:"path,omitempty"`
	Pattern      string   `json:"pattern,omitempty"`
	Limit        int      `json:"limit,omitempty"`
	AllowedPaths []string `json:"allowed_paths,omitempty"`
}

// GlobFilesResult contains matching repository entries and truncation state.
type GlobFilesResult struct {
	Files     []FileInfo `json:"files,omitempty"`
	Truncated bool       `json:"truncated"`
}
