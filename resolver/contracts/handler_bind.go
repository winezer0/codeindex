package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func bindHandlerSymbols(ctx context.Context, g memstore.ContextStore, repoPrefix string) {
	if g == nil {
		return
	}
	candidates := contractNodesMissingSymbol(ctx, g, repoPrefix)
	if len(candidates) == 0 {
		return
	}
	nodes := graphNodesInScope(ctx, g, repoPrefix)
	for _, contractNode := range candidates {
		controller, action := railsRouteTarget(contractNode)
		actionNode := findRailsActionNode(nodes, controller, action)
		if actionNode == nil {
			continue
		}
		setContractSymbol(contractNode, actionNode.ID)
		addHandlerProvideEdge(ctx, g, actionNode, contractNode)
	}
}

func contractNodesMissingSymbol(ctx context.Context, g memstore.ContextStore, repoPrefix string) []*basetypes.Node {
	var out []*basetypes.Node
	for _, n := range ContractNodes(ctx, g, repoPrefix) {
		if n == nil || n.Kind != basetypes.KindContract || n.Meta == nil {
			continue
		}
		if symbolID, _ := n.Meta[basetypes.MetaSymbolID].(string); symbolID != "" {
			continue
		}
		if contractType, _ := n.Meta[basetypes.MetaType].(string); contractType != string(contractmodel.ContractHTTP) {
			continue
		}
		if role, _ := n.Meta[basetypes.MetaRole].(string); role != string(contractmodel.RoleProvider) {
			continue
		}
		controller, action := railsRouteTarget(n)
		if controller == "" || action == "" {
			continue
		}
		out = append(out, n)
	}
	return out
}

func railsRouteTarget(n *basetypes.Node) (string, string) {
	meta, ok := n.Meta[basetypes.MetaContractMeta].(map[string]any)
	if !ok || meta == nil {
		return "", ""
	}
	controller, _ := meta[basetypes.MetaController].(string)
	action, _ := meta[basetypes.MetaAction].(string)
	return controller, action
}

func graphNodesInScope(ctx context.Context, g memstore.ContextStore, repoPrefix string) []*basetypes.Node {
	if repoPrefix == "" {
		nodes, _ := g.AllNodesContext(ctx)
		return nodes
	}
	nodes, _ := g.GetRepoNodesContext(ctx, repoPrefix)
	return nodes
}

func findRailsActionNode(nodes []*basetypes.Node, controller, action string) *basetypes.Node {
	controllerClass := railsControllerClass(controller)
	controllerFile := railsControllerFile(controller)
	for _, n := range nodes {
		if n == nil || n.Name != action {
			continue
		}
		if n.Kind != basetypes.KindMethod && n.Kind != basetypes.KindFunction {
			continue
		}
		qualName := strings.ToLower(n.QualName)
		filePath := strings.ToLower(n.FilePath)
		if strings.Contains(qualName, strings.ToLower(controllerClass)) ||
			strings.Contains(filePath, controllerFile) {
			return n
		}
	}
	return nil
}

func setContractSymbol(contractNode *basetypes.Node, symbolID string) {
	if contractNode.Meta == nil {
		contractNode.Meta = make(map[string]any)
	}
	contractNode.Meta[basetypes.MetaSymbolID] = symbolID
}

func addHandlerProvideEdge(ctx context.Context, g memstore.ContextStore, actionNode, contractNode *basetypes.Node) {
	if hasContractProvideEdge(ctx, g, actionNode.ID, contractNode.ID) {
		return
	}
	confidence := contractConfidence(contractNode)
	edge := &basetypes.Edge{
		From:       actionNode.ID,
		To:         contractNode.ID,
		Kind:       basetypes.EdgeProvides,
		SourceFile: contractNode.FilePath,
		Line:       contractNode.StartLine,
		Confidence: confidence,
		Origin:     basetypes.OriginTierByEdge(basetypes.EdgeProvides, confidence, ""),
		Via:        viaContracts,
		Meta: map[string]any{
			basetypes.MetaContractID:     contractNode.Meta[basetypes.MetaContractID],
			basetypes.MetaContractNodeID: contractNode.ID,
			basetypes.MetaType:           string(contractmodel.ContractHTTP),
			basetypes.MetaRole:           string(contractmodel.RoleProvider),
		},
	}
	edge.NormalizeEdge()
	_ = g.AddEdgeContext(ctx, edge)
}

func hasContractProvideEdge(ctx context.Context, g memstore.ContextStore, from, to string) bool {
	edges, _ := g.GetInEdgesContext(ctx, to)
	for _, e := range edges {
		if e != nil && e.From == from && e.Kind == basetypes.EdgeProvides {
			return true
		}
	}
	return false
}

func contractConfidence(n *basetypes.Node) float64 {
	if n == nil || n.Meta == nil {
		return 0.85
	}
	if confidence, ok := n.Meta[basetypes.MetaConfidence].(float64); ok && confidence > 0 {
		return confidence
	}
	return 0.85
}

func railsControllerClass(controller string) string {
	parts := strings.FieldsFunc(controller, func(r rune) bool {
		return r == '_' || r == '/' || r == '-'
	})
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		if len(part) > 1 {
			b.WriteString(part[1:])
		}
	}
	b.WriteString("Controller")
	return b.String()
}

func railsControllerFile(controller string) string {
	name := strings.ReplaceAll(controller, "/", "_")
	name = strings.ReplaceAll(name, "-", "_")
	return name + "_controller.rb"
}
