package indexer

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/winezer0/codeindex/internal/logging"
)

// defaultTransformTimeout limits the default timeout for transform subprocesses.
const defaultTransformTimeout = 30 * time.Second

// contentTransform rewrites the raw bytes of a file before parsing (offsets may change).
type contentTransform interface {
	name() string
	matches(path string) bool
	apply(ctx context.Context, path string, src []byte) ([]byte, error)
	// asLanguage returns the language this transform reclassifies matched files as, "" means no reclassification.
	asLanguage() string
}

// preParseTransform rewrites file bytes before parsing without changing any byte offsets—
// its output is exactly the same length as its input, so each symbol's line/column position
// remains relative to the original file.
// It runs before offset-changing contentTransforms (BOM stripping, command rewriting),
// so preParseTransform always sees the original layout.
type preParseTransform interface {
	name() string
	matches(path string) bool
	// rewrite returns the transformed bytes. It must return a slice of the same length as src;
	// the pipeline discards (and logs) length-changing results to ensure the offset-preservation guarantee is not silently broken.
	rewrite(path string, src []byte) []byte
}

// transformPipeline applies a set of content transforms to a file's bytes in order before the parser sees it.
// Offset-preserving prePass runs first, followed by offset-changing transforms.
type transformPipeline struct {
	prePass    []preParseTransform
	transforms []contentTransform
	logger     *slog.Logger
}

// newTransformPipeline builds the pipeline:
// always-on BOM stripper, followed by each user-declared external command transform (in config order).
func newTransformPipeline(rules []TransformRule, logger *slog.Logger) *transformPipeline {
	if logger == nil {
		logger = logging.Nop()
	}
	p := &transformPipeline{logger: logger}
	// Offset-preserving pre-parse slot: blanks out parser-harming regions without shifting positions.
	p.prePass = append(p.prePass, csharpPreprocBlankTransform{})
	p.transforms = append(p.transforms, bomStripTransform{})
	for _, r := range rules {
		if len(r.Command) == 0 {
			logger.Warn("indexer: transform rule has no command; ignored",
				slog.String("name", r.Name))
			continue
		}
		p.transforms = append(p.transforms, newCommandTransform(r))
	}
	return p
}

// addPrePass registers an offset-preserving pre-parse transform.
func (p *transformPipeline) addPrePass(t preParseTransform) {
	p.prePass = append(p.prePass, t)
}

// run applies each matching transform to src in order.
// Failed transforms are logged and skipped—preserving the previous stage's bytes so a failed handler does not discard the file.
func (p *transformPipeline) run(ctx context.Context, path string, src []byte) []byte {
	if p == nil {
		return src
	}
	if ctx == nil {
		return src
	}
	out := src
	// Offset-preserving pre-parse slot runs first: neutralizes parser-harming regions without moving any bytes,
	// so the offset-changing transforms below still see the original layout with positions intact.
	for _, t := range p.prePass {
		if !t.matches(path) {
			continue
		}
		res := t.rewrite(path, out)
		if len(res) != len(out) {
			p.logger.WarnContext(ctx, "indexer: pre-parse transform changed length; dropped to preserve offsets",
				slog.String("transform", t.name()), slog.String("file", path),
				slog.Int("want_len", len(out)), slog.Int("got_len", len(res)))
			continue
		}
		out = res
	}
	for _, t := range p.transforms {
		if !t.matches(path) {
			continue
		}
		res, err := t.apply(ctx, path, out)
		if err != nil {
			p.logger.WarnContext(ctx, "indexer: content transform failed; keeping untransformed bytes",
				slog.String("transform", t.name()), slog.String("file", path), slog.Any("error", err))
			continue
		}
		out = res
	}
	return out
}

// languageFor returns the language a transform reclassifies path as, or "" if no transform matches.
// Allows files with extensions not natively indexed (e.g. .pdf) to still reach the extractor.
func (p *transformPipeline) languageFor(path string) string {
	if p == nil {
		return ""
	}
	for _, t := range p.transforms {
		if t.asLanguage() != "" && t.matches(path) {
			return t.asLanguage()
		}
	}
	return ""
}

// sniffPrefixBytes limits the prefix size read for shebang detection on files whose extension is not recognized by the registry.
const sniffPrefixBytes = 512

// readSniffPrefix reads up to sniffPrefixBytes bytes from path for content sniffing.
// Returns nil on any error—callers treat a nil prefix as "no content available" and fall back to name-based detection.
func readSniffPrefix(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, sniffPrefixBytes)
	n, _ := f.Read(buf)
	if n <= 0 {
		return nil
	}
	return buf[:n]
}

// effectiveLanguage detects the language of a file:
// first using native extension mapping (when src is present, uses content sniffing to disambiguate ambiguous extensions like .h, .m);
// then `#!` shebang fallback for scripts with unknown extensions (reads a bounded prefix when caller has no content);
// finally any transform rule that reclassifies it.
//
// src may be nil—callers that do not read the file during traversal and staleness checks pass nil,
// still getting shebang fallback via bounded prefix read.
func (idx *Indexer) effectiveLanguage(path string, src []byte) (string, bool) {
	if lang, ok := idx.registry.DetectLanguageContent(path, src); ok {
		return lang, true
	}
	if lang, ok := contractSourceLanguage(path); ok {
		return lang, true
	}
	if len(src) == 0 {
		if prefix := readSniffPrefix(path); prefix != nil {
			if lang, ok := idx.registry.DetectLanguageContent(path, prefix); ok {
				return lang, true
			}
		}
	}
	if lang := idx.transforms.languageFor(path); lang != "" {
		return lang, true
	}
	return "", false
}

// --- Built-in transform: BOM stripping -------------------------------------------------
// bomStripTransform removes leading UTF-8 / UTF-16 byte order marks.
// A BOM at offset 0 is not whitespace to tree-sitter grammar and corrupts the first token
// (e.g. the `package` clause of a Go file), so stripping it is always correct—this transform is on for every file.
type bomStripTransform struct{}

func (bomStripTransform) name() string        { return "bom-strip" }
func (bomStripTransform) matches(string) bool { return true }
func (bomStripTransform) asLanguage() string  { return "" }
func (bomStripTransform) apply(_ context.Context, _ string, src []byte) ([]byte, error) {
	return stripBOM(src), nil
}

// stripBOM discards leading UTF-8, UTF-16LE, or UTF-16BE byte order marks.
func stripBOM(src []byte) []byte {
	switch {
	case len(src) >= 3 && src[0] == 0xEF && src[1] == 0xBB && src[2] == 0xBF:
		return src[3:]
	case len(src) >= 2 && src[0] == 0xFF && src[1] == 0xFE:
		return src[2:]
	case len(src) >= 2 && src[0] == 0xFE && src[1] == 0xFF:
		return src[2:]
	default:
		return src
	}
}

// --- User-pluggable: external command --------------------------------------------------
// commandTransform pipes file content through an external program: content goes in via stdin, transformed content comes out via stdout.
type commandTransform struct {
	rname   string
	glob    string
	argv    []string
	asLang  string
	timeout time.Duration
}

func newCommandTransform(r TransformRule) *commandTransform {
	timeout := defaultTransformTimeout
	if r.TimeoutSeconds > 0 {
		timeout = time.Duration(r.TimeoutSeconds) * time.Second
	}
	name := r.Name
	if name == "" {
		name = r.Command[0]
	}
	return &commandTransform{
		rname:   name,
		glob:    r.Glob,
		argv:    append([]string(nil), r.Command...),
		asLang:  r.Language,
		timeout: timeout,
	}
}
func (c *commandTransform) name() string       { return c.rname }
func (c *commandTransform) asLanguage() string { return c.asLang }
func (c *commandTransform) matches(path string) bool {
	if c.glob == "" {
		return true
	}
	matched, err := filepath.Match(c.glob, filepath.ToSlash(path))
	if err != nil {
		// Invalid glob pattern: fall back to suffix matching
		return strings.HasSuffix(filepath.ToSlash(path), strings.TrimPrefix(c.glob, "*"))
	}
	return matched
}
func (c *commandTransform) apply(ctx context.Context, _ string, src []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	// argv is operator-declared configuration, not user-derived input.
	cmd := exec.CommandContext(ctx, c.argv[0], c.argv[1:]...) //nolint:gosec
	cmd.Stdin = bytes.NewReader(src)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		if stderr := strings.TrimSpace(errBuf.String()); stderr != "" {
			return nil, fmt.Errorf("%w: %s", err, stderr)
		}
		return nil, err
	}
	return out.Bytes(), nil
}

// --- Built-in pre-parse: C# conditional compilation directive blanking ------------------------------------
// csharpPreprocRe matches C# conditional compilation directive lines—`#if` / `#elif` / `#else` / `#endif`,
// from the first non-whitespace token on the line (C# requires this, so anchored at line start) to end of line.
// Structural directives `#region` / `#pragma` / `#nullable` / `#define` parse correctly and are intentionally left untouched.
var csharpPreprocRe = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:if|elif|else|endif)\b[^\n]*`)

// csharpPreprocBlankTransform blanks out C# conditional compilation directive lines before parsing.
// The tree-sitter C# grammar does not parse certain preprocessor forms correctly; blanking directive lines (while preserving guarded code on both #if/#else branches,
// which is the correct default for a code graph that indexes all symbols regardless of build flags) works around this.
// Replacement is character-by-character with spaces, preserving tabs and newlines, so file length and each symbol's line/column stay exact:
// this is an offset-preserving pre-parse transform.
type csharpPreprocBlankTransform struct{}

func (csharpPreprocBlankTransform) name() string { return "csharp-preproc-blank" }
func (csharpPreprocBlankTransform) matches(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".cs")
}
func (csharpPreprocBlankTransform) rewrite(_ string, src []byte) []byte {
	return blankCSharpPreprocDirectives(src)
}

// blankCSharpPreprocDirectives replaces each conditional compilation directive line's characters with spaces (preserving tabs and newlines),
// keeping byte length identical. Returns src directly when it contains no `#`.
func blankCSharpPreprocDirectives(src []byte) []byte {
	if !bytes.ContainsRune(src, '#') {
		return src
	}
	return csharpPreprocRe.ReplaceAllFunc(src, func(m []byte) []byte {
		out := make([]byte, len(m))
		for i, b := range m {
			if b == '\t' {
				out[i] = '\t' // preserve tab columns
			} else {
				out[i] = ' '
			}
		}
		return out
	})
}
