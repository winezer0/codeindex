package engine

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/parser/basetypes"
)

// pathFingerprint generates a semantic path identity from the ordered graph
// node locations. Edge kinds and call-site metadata are intentionally omitted.
func pathFingerprint(hops []types.PathHop) string {
	return types.SemanticPathID(hops)
}

// rawPathFingerprint returns a deterministic identity for selecting one path
// among semantically equivalent paths. It is not used for semantic deduplication.
func rawPathFingerprint(hops []types.PathHop) string {
	var builder strings.Builder
	for _, hop := range hops {
		if hop.From != nil {
			writeIdentityPart(&builder, hop.From.ID)
			writeIdentityPart(&builder, types.NodeIdentity(hop.From))
		} else {
			writeIdentityPart(&builder, "")
			writeIdentityPart(&builder, "")
		}
		if hop.Edge != nil {
			identity := hop.Edge.CoverageIdentity()
			if identity == "" {
				return ""
			}
			writeIdentityPart(&builder, identity)
			writeIdentityPart(&builder, string(hop.Edge.Kind))
			writeIdentityPart(&builder, hop.Edge.Origin)
			writeIdentityPart(&builder, string(hop.Edge.TraversalDirection))
			writeIdentityPart(&builder, hop.Edge.SourceFile)
			writeIdentityPart(&builder, fmt.Sprint(hop.Edge.Line))
			writeIdentityPart(&builder, fmt.Sprint(hop.Edge.SourceCol))
			writeIdentityPart(&builder, string(hop.Edge.ResolutionState))
		} else {
			for range 8 {
				writeIdentityPart(&builder, "")
			}
		}
		if hop.To != nil {
			writeIdentityPart(&builder, hop.To.ID)
			writeIdentityPart(&builder, types.NodeIdentity(hop.To))
		} else {
			writeIdentityPart(&builder, "")
			writeIdentityPart(&builder, "")
		}
	}
	return builder.String()
}

// writeIdentityPart appends one collision-safe length-prefixed value.
func writeIdentityPart(builder *strings.Builder, value string) {
	fmt.Fprintf(builder, "%d:%s", len(value), value)
}

// extractSnippets batch-extracts source code snippets for Findings.
func (e *Engine) extractSnippets(findings []*types.Finding) error {
	if e.config.Extractor == nil {
		return nil
	}
	var errs []error
	for _, f := range findings {
		errs = append(errs, e.extractFindingSnippets(f)...)
	}
	return errors.Join(errs...)
}

// extractFindingSnippets extracts source code snippets for a single Finding.
func (e *Engine) extractFindingSnippets(f *types.Finding) []error {
	if f == nil {
		return nil
	}
	var errs []error
	seen := make(map[string]struct{}, len(f.SourceSnippets))
	validSnippets := f.SourceSnippets[:0]
	for _, snippet := range f.SourceSnippets {
		snippet.FilePath = basetypes.NormalizePhysicalPath(strings.TrimSpace(snippet.FilePath))
		if !validSnippetLocation(snippet.FilePath, snippet.StartLine) {
			continue
		}
		validSnippets = append(validSnippets, snippet)
		seen[sourceSnippetKey(snippet.FilePath, snippet.StartLine, snippet.EndLine)] = struct{}{}
	}
	f.SourceSnippets = validSnippets
	addSnippet := func(filePath string, startLine, endLine int, language string) {
		filePath = basetypes.NormalizePhysicalPath(strings.TrimSpace(filePath))
		if !validSnippetLocation(filePath, startLine) {
			return
		}
		if endLine < startLine {
			endLine = startLine
		}
		key := sourceSnippetKey(filePath, startLine, endLine)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		excerpt, err := e.config.Extractor.ExtractContext(filePath, startLine, endLine, e.config.ContextLines)
		if err != nil {
			delete(seen, key)
			errs = append(errs, fmt.Errorf(snippetExtractionMessage, filePath, startLine, endLine, err))
			return
		}
		actualKey := sourceSnippetKey(filePath, excerpt.StartLine, excerpt.EndLine)
		if actualKey != key {
			if _, exists := seen[actualKey]; exists {
				return
			}
			seen[actualKey] = struct{}{}
		}
		f.SourceSnippets = append(f.SourceSnippets, types.SourceSnippet{
			FilePath:  filePath,
			StartLine: excerpt.StartLine,
			EndLine:   excerpt.EndLine,
			Content:   excerpt.Content,
			Language:  language,
		})
	}
	if f.Subject != nil {
		addSnippet(f.Subject.FilePath, f.Subject.StartLine, f.Subject.EndLine, f.Subject.Language)
	}
	if f.Target != nil {
		addSnippet(f.Target.FilePath, f.Target.StartLine, f.Target.EndLine, f.Target.Language)
	}
	for _, hop := range f.Path {
		if hop.From != nil {
			addSnippet(hop.From.FilePath, hop.From.StartLine, hop.From.EndLine, hop.From.Language)
		}
		if hop.To != nil {
			addSnippet(hop.To.FilePath, hop.To.StartLine, hop.To.EndLine, hop.To.Language)
		}
	}
	return errs
}

// validSnippetLocation reports whether a source span can be read safely.
func validSnippetLocation(filePath string, startLine int) bool {
	return basetypes.HasSourcePath(filePath) && startLine > 0
}

// sourceSnippetKey returns the normalized identity of a source range.
func sourceSnippetKey(filePath string, startLine, endLine int) string {
	normalized := filepath.ToSlash(filepath.Clean(filePath))
	if runtime.GOOS == "windows" {
		normalized = strings.ToLower(normalized)
	}
	return fmt.Sprintf("%s:%d:%d", normalized, startLine, endLine)
}
