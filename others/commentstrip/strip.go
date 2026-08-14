// Package commentstrip removes source comments with language-aware lexical scanning.
//
// The package preserves strings, character literals, raw strings, line breaks,
// and source offsets. It does not build an AST or use Tree-sitter.
package commentstrip

import (
	"errors"
	"fmt"
)

var (
	// ErrUnsupportedLanguage reports that no comment syntax is registered for a language.
	ErrUnsupportedLanguage = errors.New("commentstrip: unsupported language")
)

// Options controls which comments are retained during stripping.
type Options struct {
	PreserveDocComments    bool
	PreserveMarkedComments bool
	PreserveDirectives     bool
	PreserveKeywords       []string
}

// DefaultOptions returns the strict policy that removes all comments.
func DefaultOptions() Options {
	return Options{}
}

// StripComments removes comments from source according to language syntax.
// Removed comment bytes become spaces while line breaks are preserved, so
// source positions and token separation remain stable.
func StripComments(source, language string) (string, error) {
	return Strip(source, language, DefaultOptions())
}

// Strip removes comments from source using the supplied policy.
func Strip(source, language string, opts Options) (string, error) {
	syntax, err := syntaxForLanguage(language)
	if err != nil {
		return "", err
	}
	return scanSource(source, syntax, opts), nil
}

func unsupportedLanguage(language string) error {
	return fmt.Errorf("%w: %q", ErrUnsupportedLanguage, language)
}
