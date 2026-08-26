package resolver

import "context"

// DynamicDispatchResolver resolves parser-emitted dynamic call facts into
// bounded candidate evidence without materializing speculative call edges.
type DynamicDispatchResolver interface {
	ResolveDynamicDispatch(context.Context) (int, error)
}
