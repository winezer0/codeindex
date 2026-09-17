// Package pathcontext assembles whole-callable source for graph paths.
package pathcontext

import (
	"context"
	"errors"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	defaultMaxCallables   = 12
	defaultMaxSourceBytes = 128 * 1024
)

type flowQuerier interface {
	QueryFlowPaths(context.Context, toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error)
}

type callableResolver interface {
	GetEnclosingCallable(context.Context, toolscontract.EnclosingCallableRequest) (toolscontract.EnclosingCallableResult, error)
}

type sourceReader interface {
	ReadFile(context.Context, toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error)
}

// Service composes existing CodeIndex query capabilities without opening a
// second graph or source root.
type Service struct {
	flow     flowQuerier
	callable callableResolver
	source   sourceReader
}

// New creates a path-context service over shared query capabilities.
func New(flow flowQuerier, callable callableResolver, source sourceReader) (*Service, error) {
	if flow == nil || callable == nil || source == nil {
		return nil, errors.New("pathcontext: nil dependency")
	}
	return &Service{flow: flow, callable: callable, source: source}, nil
}
