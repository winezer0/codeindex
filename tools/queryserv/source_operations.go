package queryserv

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// SourceOperationRuntime owns parser resources independently of borrowed graph readers.
// Services in one Session may share it; its Session owner must close it.
type SourceOperationRuntime struct {
	syntaxMu       sync.Mutex
	syntaxRegistry *tsmgr.Registry
	syntaxClosed   bool
}

// NewSourceOperationRuntime creates an empty, lazily initialized parser runtime.
func NewSourceOperationRuntime() *SourceOperationRuntime { return &SourceOperationRuntime{} }

const (
	sourceOperationRegistryCloseError = "close syntax registry: %w"
	sourceOperationServiceClosed      = "source operation service is closed"
)

// SourceOperations reads current confined source and asks its registered parser for syntax ranges.
func (s *Service) SourceOperations(ctx context.Context, req toolscontract.SourceOperationsRequest) (out toolscontract.SourceOperationsResult, err error) {
	s.syntaxMu.Lock()
	defer s.syntaxMu.Unlock()
	if s.syntaxClosed {
		return out, errors.New(sourceOperationServiceClosed)
	}
	var source strings.Builder
	for line := 1; line <= 4000; {
		page, readErr := s.ReadFile(ctx, toolscontract.ReadFileRequest{FilePath: req.FilePath, StartLine: line, MaxLines: 400, AllowedPaths: req.AllowedPaths})
		if readErr != nil {
			return out, readErr
		}
		source.WriteString(page.Content)
		if !page.Truncated {
			break
		}
		if page.NextStartLine <= line || page.NextStartLine > 4000 {
			return toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxSourceBudgetExhausted}}, nil
		}
		source.WriteByte('\n')
		line = page.NextStartLine
	}
	if s.syntaxRegistry == nil {
		registry := tsmgr.NewRegistry()
		if err = registry.RegisterAll(); err != nil {
			return out, errors.Join(err, registry.Close())
		}
		s.syntaxRegistry = registry
	}
	extractor, ok := s.syntaxRegistry.GetByExtension(filepath.Ext(req.FilePath))
	if !ok {
		return toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxLanguageUnavailable}}, nil
	}
	port, ok := extractor.(interface {
		SourceOperationSpans(string, []byte) ([]basetypes.SyntaxFact, error)
	})
	if !ok {
		return toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxOperationsUnavailable}}, nil
	}
	facts, err := port.SourceOperationSpans(req.FilePath, []byte(source.String()))
	if errors.Is(err, pipeline.ErrSourceOperationUnavailable) {
		return toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxOperationsUnavailable}}, nil
	}
	if errors.Is(err, pipeline.ErrSourceOperationBudget) {
		out.Gaps = append(out.Gaps, toolscontract.GapSyntaxOperationBudget)
	} else if err != nil {
		return out, err
	}
	for _, fact := range facts {
		out.Operations = append(out.Operations, toolscontract.SourceOperation{Kind: fact.Type, Text: fact.Text, StartLine: fact.StartLine, EndLine: fact.EndLine})
	}
	return out, nil
}

// CloseSourceOperations releases syntax resources owned by this query service.
func (s *SourceOperationRuntime) CloseSourceOperations() error {
	s.syntaxMu.Lock()
	defer s.syntaxMu.Unlock()
	s.syntaxClosed = true
	if s.syntaxRegistry == nil {
		return nil
	}
	err := s.syntaxRegistry.Close()
	s.syntaxRegistry = nil
	if err != nil {
		return fmt.Errorf(sourceOperationRegistryCloseError, err)
	}
	return nil
}
