package calltarget

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CallableArgumentTargets reuses exact lexical initializer selection for actual argument facts.
func CallableArgumentTargets(ctx context.Context, graph graph_store.ContextReader, arguments []*basetypes.Edge) (map[basetypes.EdgeKey]string, error) {
	result := map[basetypes.EdgeKey]string{}
	if len(arguments) == 0 {
		return result, nil
	}
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if graph == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	resolver, err := buildResolverContextFor(ctx, graph, resolverContextCallback, nil, false)
	if err != nil {
		return nil, err
	}
	for _, argument := range arguments {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if argument == nil || argument.Kind != basetypes.EdgeArgOf {
			continue
		}
		if target := callableArgumentTarget(resolver, argument); target != nil {
			result[basetypes.EdgeKeyOf(argument)] = target.ID
		}
	}
	return result, nil
}
