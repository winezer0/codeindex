package toolscontract

// ReadFileRequest identifies a bounded source file read.
type ReadFileRequest struct {
	FilePath     string   `json:"file_path"`
	Offset       int      `json:"offset,omitempty"` // One-based starting line; values below one select line one.
	Limit        int      `json:"limit,omitempty"`
	AllowedPaths []string `json:"allowed_paths,omitempty"`
}

// ReadFileResult contains source text and its bounded line range.
type ReadFileResult struct {
	FilePath   string `json:"file_path"`
	Content    string `json:"content"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
	TotalLines int    `json:"total_lines"`
	Truncated  bool   `json:"truncated"`
}

// CodeSnippetRequest identifies a source range with surrounding context.
type CodeSnippetRequest struct {
	FilePath     string   `json:"file_path"`
	StartLine    int      `json:"start_line"`
	EndLine      int      `json:"end_line,omitempty"`
	Context      int      `json:"context,omitempty"`
	AllowedPaths []string `json:"allowed_paths,omitempty"`
}

// CodeSnippetResult contains a highlighted source range.
type CodeSnippetResult struct {
	FilePath   string `json:"file_path"`
	Content    string `json:"content"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
	TotalLines int    `json:"total_lines"`
	Truncated  bool   `json:"truncated"`
}

// FileInfo describes one repository entry.
type FileInfo struct {
	Path       string `json:"path"`
	IsDir      bool   `json:"is_dir"`
	Size       int64  `json:"size"`
	ModifiedAt string `json:"modified_at,omitempty"`
}

// ListFilesRequest identifies a bounded directory listing.
type ListFilesRequest struct {
	Path         string   `json:"path,omitempty"`
	Pattern      string   `json:"pattern,omitempty"`
	Limit        int      `json:"limit,omitempty"`
	AllowedPaths []string `json:"allowed_paths,omitempty"`
}

// ListFilesResult contains repository entries and truncation state.
type ListFilesResult struct {
	Files     []FileInfo `json:"files,omitempty"`
	Truncated bool       `json:"truncated"`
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
