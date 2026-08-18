// Package contracts provides resolver-side contract enrichment.
package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Semantic category constants extracted from EdgeArgOf edges.
const (
	SemanticCategoryResponseEncode = "response_encode"
	SemanticCategoryRequestBinding = "request_binding"
	SemanticCategoryQueryGet       = "query_get"
	SemanticCategoryFormValue      = "form_value"
	SemanticCategoryPathValue      = "path_value"
	SemanticCategoryHeaderValue    = "header_value"
)

// EnrichFromDataflow scans EdgeArgOf semantic labels and enriches Contract nodes.
func EnrichFromDataflow(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	var count int
	err := withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		count, err = enrichFromDataflowReader(ctx, reader)
		return err
	})
	return count, err
}

func enrichFromDataflowReader(ctx context.Context, g graph_store.ContextReader) (int, error) {
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return 0, err
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, g)
	if err != nil {
		return 0, err
	}

	type info struct {
		respTypes []string
		reqTypes  []string
		queries   []string
	}
	bySymbol := map[string]*info{}

	for _, e := range edges {
		if e.Kind != basetypes.EdgeArgOf || e.Meta == nil {
			continue
		}
		cat, _ := e.Meta[basetypes.MetaSemanticCategory].(string)
		if cat == "" {
			continue
		}
		fnID := ownerID(e.From)
		if fnID == "" {
			continue
		}
		si := bySymbol[fnID]
		if si == nil {
			si = &info{}
			bySymbol[fnID] = si
		}
		switch cat {
		case SemanticCategoryResponseEncode:
			if h, _ := e.Meta[basetypes.MetaHelper].(string); h != "" {
				si.respTypes = append(si.respTypes, h)
			}
		case SemanticCategoryRequestBinding:
			if h, _ := e.Meta[basetypes.MetaHelper].(string); h != "" {
				si.reqTypes = append(si.reqTypes, h)
			}
		case SemanticCategoryQueryGet, SemanticCategoryFormValue, SemanticCategoryPathValue, SemanticCategoryHeaderValue:
			if k, _ := e.Meta[basetypes.MetaQueryKey].(string); k != "" {
				si.queries = append(si.queries, k)
			}
		}
	}

	count := 0
	for _, n := range nodes {
		if n.Kind != basetypes.KindContract || n.Meta == nil {
			continue
		}
		sid, _ := n.Meta[basetypes.MetaSymbolID].(string)
		si := bySymbol[sid]
		if si == nil {
			continue
		}
		cm, _ := n.Meta[basetypes.MetaContractMeta].(map[string]any)
		if cm == nil {
			cm = map[string]any{}
			n.Meta[basetypes.MetaContractMeta] = cm
		}
		if len(si.respTypes) > 0 {
			cm["response_type"] = si.respTypes[0]
			cm["schema_source"] = "extracted"
			count++
		}
		if len(si.reqTypes) > 0 {
			cm["request_type"] = si.reqTypes[0]
			cm["schema_source"] = "extracted"
			count++
		}
		if len(si.queries) > 0 {
			cm["query_params"] = si.queries
			count++
		}
	}
	return count, nil
}

func ownerID(localID string) string {
	if idx := strings.Index(localID, "#local:"); idx > 0 {
		return localID[:idx]
	}
	if idx := strings.Index(localID, "#param:"); idx > 0 {
		return localID[:idx]
	}
	return ""
}
