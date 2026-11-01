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
	sourceOperationRuntimeRequired    = "source operation runtime is required"
	sourceOperationFileUnavailable    = "source operation file service is unavailable"
)

// SourceOperations reads current confined source and asks its registered parser for syntax ranges.
func (s *Service) SourceOperations(ctx context.Context, req toolscontract.SourceOperationsRequest) (out toolscontract.SourceOperationsResult, err error) {
	runtime := s.syntaxRuntime
	runtime.syntaxMu.Lock()
	defer runtime.syntaxMu.Unlock()
	if err := callerContext(ctx); err != nil {
		return out, err
	}
	if runtime.syntaxClosed {
		return out, errors.New(sourceOperationServiceClosed)
	}
	source, gaps, err := s.sourceOperationBytes(ctx, req)
	if err != nil || len(gaps) != 0 {
		return toolscontract.SourceOperationsResult{Gaps: gaps}, err
	}
	if runtime.syntaxRegistry == nil {
		registry := tsmgr.NewRegistry()
		if err = registry.RegisterAll(); err != nil {
			return out, errors.Join(err, registry.Close())
		}
		runtime.syntaxRegistry = registry
	}
	extractor, ok := runtime.syntaxRegistry.GetByExtension(filepath.Ext(req.FilePath))
	if !ok {
		return toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxLanguageUnavailable}}, nil
	}
	port, ok := extractor.(interface {
		SourceOperationSpans(string, []byte) ([]basetypes.SourceOperationFact, error)
	})
	if !ok {
		return toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxOperationsUnavailable}}, nil
	}
	facts, err := port.SourceOperationSpans(req.FilePath, source)
	if contextErr := callerContext(ctx); contextErr != nil {
		return toolscontract.SourceOperationsResult{}, contextErr
	}
	if errors.Is(err, pipeline.ErrSourceOperationUnavailable) {
		return toolscontract.SourceOperationsResult{Gaps: []string{toolscontract.GapSyntaxOperationsUnavailable}}, nil
	}
	if errors.Is(err, pipeline.ErrSourceOperationBudget) {
		out.Gaps = append(out.Gaps, toolscontract.GapSyntaxOperationBudget)
	} else if err != nil {
		return out, err
	}
	for _, fact := range facts {
		if req.StartLine > 0 && (fact.StartLine < req.StartLine || fact.EndLine > req.EndLine) {
			continue
		}
		out.Operations = append(out.Operations, toolscontract.SourceOperationFromFact(fact))
	}
	return out, nil
}

// sourceOperationBytes preserves full-file parser context while bounding reads and selecting output ranges.
func (s *Service) sourceOperationBytes(ctx context.Context, req toolscontract.SourceOperationsRequest) ([]byte, []string, error) {
	if req.StartLine != 0 || req.EndLine != 0 {
		if req.StartLine <= 0 || req.EndLine < req.StartLine {
			return nil, []string{toolscontract.GapSyntaxInvalidRange}, nil
		}
		if s.fileService == nil {
			return nil, nil, errors.New(sourceOperationFileUnavailable)
		}
		source, err := s.fileService.ReadSource(ctx, req.FilePath, req.AllowedPaths)
		if err == nil && req.EndLine > strings.Count(string(source), "\n")+1 {
			return nil, []string{toolscontract.GapSyntaxInvalidRange}, nil
		}
		return source, nil, err
	}
	var source strings.Builder
	for line := 1; line <= 4000; {
		page, readErr := s.ReadFile(ctx, toolscontract.ReadFileRequest{FilePath: req.FilePath, StartLine: line, MaxLines: 400, AllowedPaths: req.AllowedPaths})
		if readErr != nil {
			return nil, nil, readErr
		}
		source.WriteString(page.Content)
		if !page.Truncated {
			break
		}
		if page.NextStartLine <= line || page.NextStartLine > 4000 {
			return nil, []string{toolscontract.GapSyntaxSourceBudgetExhausted}, nil
		}
		source.WriteByte('\n')
		line = page.NextStartLine
	}
	return []byte(source.String()), nil, nil
}

// CloseSourceOperations closes only resources owned by this service; borrowed runtimes remain live.
func (s *Service) CloseSourceOperations() error {
	if !s.ownsSyntaxRuntime {
		return nil
	}
	return s.syntaxRuntime.CloseSourceOperations()
}

// CloseSourceOperations releases parser resources owned by a Session or standalone query service.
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
