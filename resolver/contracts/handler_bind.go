package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

func bindHandlerSymbols(ctx context.Context, g graph_store.ContextGraphWriter, repoPrefix string) error {
	if g == nil {
		return nil
	}
	var candidates, nodes []*basetypes.Node
	err := withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		candidates, err = contractNodesMissingSymbol(ctx, reader, repoPrefix)
		if err != nil || len(candidates) == 0 {
			return err
		}
		nodes, err = graphNodesInScope(ctx, reader, repoPrefix)
		return err
	})
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return nil
	}
	for _, contractNode := range candidates {
		controller, action := railsRouteTarget(contractNode)
		actionNode := findRailsActionNode(nodes, controller, action)
		if actionNode == nil {
			continue
		}
		setContractSymbol(contractNode, actionNode.ID)
		if err := addHandlerProvideEdge(ctx, g, actionNode, contractNode); err != nil {
			return err
		}
	}
	return nil
}

func contractNodesMissingSymbol(ctx context.Context, g graph_store.ContextReader, repoPrefix string) ([]*basetypes.Node, error) {
	var out []*basetypes.Node
	nodes, err := ContractNodes(ctx, g, repoPrefix)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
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
	return out, nil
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

func graphNodesInScope(ctx context.Context, g graph_store.ContextReader, repoPrefix string) ([]*basetypes.Node, error) {
	if repoPrefix == "" {
		return g.AllNodesContext(ctx)
	}
	return graph_store.ReadNodesByQueryStrict(ctx, g, graph_store.NodeQuery{RepoPrefixes: []string{repoPrefix}})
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

func addHandlerProvideEdge(ctx context.Context, g graph_store.ContextGraphWriter, actionNode, contractNode *basetypes.Node) error {
	hasEdge, err := hasContractProvideEdge(ctx, g, actionNode.ID, contractNode.ID)
	if err != nil {
		return err
	}
	if hasEdge {
		return nil
	}
	confidence := contractConfidence(contractNode)
	edge := &basetypes.Edge{
		From:       actionNode.ID,
		To:         contractNode.ID,
		Kind:       basetypes.EdgeProvides,
		SourceFile: contractNode.FilePath,
		Line:       contractNode.StartLine,
		Origin:     basetypes.OriginTierByEdge(basetypes.EdgeProvides, confidence, ""),
		Vias:       []string{basetypes.ViaContracts},
		Meta: map[string]any{
			basetypes.MetaContractID:     contractNode.Meta[basetypes.MetaContractID],
			basetypes.MetaContractNodeID: contractNode.ID,
			basetypes.MetaType:           string(contractmodel.ContractHTTP),
			basetypes.MetaRole:           string(contractmodel.RoleProvider),
		},
	}
	edge.NormalizeEdge()
	return g.AddEdgeContext(ctx, edge)
}

func hasContractProvideEdge(ctx context.Context, g graph_store.ContextReader, from, to string) (bool, error) {
	edges, err := g.GetInEdgesContext(ctx, to)
	if err != nil {
		return false, err
	}
	for _, e := range edges {
		if e != nil && e.From == from && e.To == to && e.Kind == basetypes.EdgeProvides {
			return true, nil
		}
	}
	return false, nil
}

func contractConfidence(n *basetypes.Node) float64 {
	if n == nil || n.Meta == nil {
		return 0.85
	}
	if origin, ok := n.Meta[basetypes.MetaContractOrigin].(string); ok && origin != "" {
		return basetypes.OriginScore(origin, basetypes.EdgeProvides)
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
