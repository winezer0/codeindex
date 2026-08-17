package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

func bindHandlerSymbols(g memstore.ContextStore, repoPrefix string) {
	if g == nil {
		return
	}
	candidates := contractNodesMissingSymbol(g, repoPrefix)
	if len(candidates) == 0 {
		return
	}
	nodes := graphNodesInScope(g, repoPrefix)
	for _, contractNode := range candidates {
		controller, action := railsRouteTarget(contractNode)
		actionNode := findRailsActionNode(nodes, controller, action)
		if actionNode == nil {
			continue
		}
		setContractSymbol(contractNode, actionNode.ID)
		addHandlerProvideEdge(g, actionNode, contractNode)
	}
}

func contractNodesMissingSymbol(g memstore.ContextStore, repoPrefix string) []*basetypes.Node {
	var out []*basetypes.Node
	for _, n := range ContractNodes(g, repoPrefix) {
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

func graphNodesInScope(g memstore.ContextStore, repoPrefix string) []*basetypes.Node {
	if repoPrefix == "" {
		return memstore.ReadAllNodes(context.Background(), g)
	}
	return memstore.ReadRepoNodes(context.Background(), g, repoPrefix)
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

func addHandlerProvideEdge(g memstore.ContextStore, actionNode, contractNode *basetypes.Node) {
	if hasContractProvideEdge(g, actionNode.ID, contractNode.ID) {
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
	g.AddEdge(edge)
}

func hasContractProvideEdge(g memstore.ContextStore, from, to string) bool {
	for _, e := range memstore.ReadInEdges(context.Background(), g, to) {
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
