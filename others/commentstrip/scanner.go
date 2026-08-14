package commentstrip

import (
	"bytes"
	"strings"
)

type commentKind uint8

const (
	lineComment commentKind = iota
	blockComment
)

type sourceScanner struct {
	source []byte
	syntax commentSyntax
	opts   Options
}

func scanSource(source string, syntax commentSyntax, opts Options) string {
	scanner := sourceScanner{
		source: []byte(source),
		syntax: syntax,
		opts:   opts,
	}
	return string(scanner.scan())
}

func (s sourceScanner) scan() []byte {
	out := make([]byte, 0, len(s.source))
	for i := 0; i < len(s.source); {
		if end, ok := s.scanQuoted(i); ok {
			out = append(out, s.source[i:end]...)
			i = end
			continue
		}
		if end, kind, ok := s.scanComment(i); ok {
			raw := s.source[i:end]
			if s.shouldPreserve(raw, kind) {
				out = append(out, raw...)
			} else {
				out = maskComment(out, raw)
			}
			i = end
			continue
		}
		out = append(out, s.source[i])
		i++
	}
	return out
}

func (s sourceScanner) scanQuoted(start int) (int, bool) {
	if s.syntax.longBracket {
		if end, ok := scanLongBracket(s.source, start); ok {
			return end, true
		}
	}
	for _, quote := range s.syntax.quotes {
		if !hasToken(s.source, start, quote) {
			continue
		}
		return scanQuoted(s.source, start, quote)
	}
	return 0, false
}

func scanQuoted(source []byte, start int, quote string) (int, bool) {
	multiline := quote == "`" || len(quote) == 3
	i := start + len(quote)
	for i < len(source) {
		if source[i] == '\\' && i+1 < len(source) {
			i += 2
			continue
		}
		if !multiline && (source[i] == '\n' || source[i] == '\r') {
			return 0, false
		}
		if hasToken(source, i, quote) {
			return i + len(quote), true
		}
		i++
	}
	return 0, false
}

func (s sourceScanner) scanComment(start int) (int, commentKind, bool) {
	if s.syntax.longBracket && hasToken(s.source, start, "--") {
		if end, ok := scanLongBracket(s.source, start+2); ok {
			return end, blockComment, true
		}
	}
	if s.syntax.blockOpen != "" && hasToken(s.source, start, s.syntax.blockOpen) {
		return scanBlockComment(s.source, start, s.syntax), blockComment, true
	}
	for _, marker := range s.syntax.lineMarkers {
		if hasToken(s.source, start, marker) {
			return scanLineComment(s.source, start), lineComment, true
		}
	}
	return 0, lineComment, false
}

func scanLongBracket(source []byte, start int) (int, bool) {
	if start < 0 || start >= len(source) || source[start] != '[' {
		return 0, false
	}
	i := start + 1
	for i < len(source) && source[i] == '=' {
		i++
	}
	if i >= len(source) || source[i] != '[' {
		return 0, false
	}
	equals := strings.Repeat("=", i-start-1)
	close := "]" + equals + "]"
	if end := bytes.Index(source[i+1:], []byte(close)); end >= 0 {
		return i + 1 + end + len(close), true
	}
	return len(source), true
}

func scanLineComment(source []byte, start int) int {
	for i := start; i < len(source); i++ {
		if source[i] == '\n' {
			return i
		}
	}
	return len(source)
}

func scanBlockComment(source []byte, start int, syntax commentSyntax) int {
	depth := 1
	i := start + len(syntax.blockOpen)
	for i < len(source) {
		if syntax.nestedBlock && hasToken(source, i, syntax.blockOpen) {
			depth++
			i += len(syntax.blockOpen)
			continue
		}
		if hasToken(source, i, syntax.blockClose) {
			depth--
			i += len(syntax.blockClose)
			if depth == 0 {
				return i
			}
			continue
		}
		i++
	}
	return len(source)
}

func (s sourceScanner) shouldPreserve(raw []byte, kind commentKind) bool {
	text := strings.TrimSpace(string(raw))
	if s.opts.PreserveDocComments && s.isDocComment(text, kind) {
		return true
	}
	if s.opts.PreserveDirectives && s.hasPrefix(text, s.syntax.directivePrefixes) {
		return true
	}
	if s.opts.PreserveMarkedComments && containsMarker(text, s.opts.PreserveKeywords) {
		return true
	}
	return s.opts.PreserveMarkedComments && containsMarker(text, defaultPreserveKeywords)
}

func (s sourceScanner) isDocComment(text string, kind commentKind) bool {
	if kind == lineComment {
		return s.hasPrefix(text, s.syntax.docLinePrefixes)
	}
	return s.hasPrefix(text, s.syntax.docBlockPrefixes)
}

func (s sourceScanner) hasPrefix(text string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

var defaultPreserveKeywords = []string{
	"todo", "fixme", "hack", "note", "bug", "xxx",
	"nolint", "noqa", "nosec", "eslint-disable", "prettier-ignore",
}

func containsMarker(text string, custom []string) bool {
	lower := strings.ToLower(text)
	for _, marker := range defaultPreserveKeywords {
		if marker != "" && strings.Contains(lower, strings.ToLower(marker)) {
			return true
		}
	}
	for _, marker := range custom {
		if marker != "" && strings.Contains(lower, strings.ToLower(marker)) {
			return true
		}
	}
	return false
}

func maskComment(out, raw []byte) []byte {
	for _, b := range raw {
		switch b {
		case '\n', '\r':
			out = append(out, b)
		default:
			out = append(out, ' ')
		}
	}
	return out
}

func hasToken(source []byte, start int, token string) bool {
	if token == "" || start < 0 || start+len(token) > len(source) {
		return false
	}
	return bytes.Equal(source[start:start+len(token)], []byte(token))
}
