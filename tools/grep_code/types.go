// Package grepcode implements bounded, read-only repository text search.
package grepcode

import (
	"errors"
	"path/filepath"
)

var ErrEmptyPattern = errors.New("grep code: empty pattern")

type Request struct {
	Pattern         string
	Path            string
	Glob            string
	CaseInsensitive bool
	MaxResults      int
	AllowedPaths    []string
}

type Match struct {
	FilePath string `json:"file_path"`
	Line     int    `json:"line"`
	Content  string `json:"content"`
}

type Result struct {
	Matches   []Match `json:"matches,omitempty"`
	Truncated bool    `json:"truncated"`
}

type Searcher struct {
	root         string
	maxFileBytes int64
	maxFiles     int
	maxResults   int
}

func New(root string) (*Searcher, error) {
	if root == "" {
		return nil, errors.New("grep code: empty repository root")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Searcher{root: filepath.Clean(abs), maxFileBytes: 4 << 20, maxFiles: 10000, maxResults: 200}, nil
}
