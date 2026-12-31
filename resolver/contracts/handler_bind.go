package contracts

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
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
		actions := findRailsActionNodes(nodes, contractNode, controller, action)
		if len(actions) != 1 {
			annotateRouteBindingDiagnostics(contractNode, actions)
			status := basetypes.ContractBindingNotFound
			if len(actions) > 1 {
				status = basetypes.ContractBindingAmbiguous
			}
			contractNode.Meta[basetypes.MetaContractBindingStatus] = string(status)
			if err := g.AddNodeContext(ctx, contractNode); err != nil {
				return err
			}
			continue
		}
		actionNode := actions[0]
		contractmodel.BindProvider(contractNode, actionNode)
		clearRouteBindingDiagnostics(contractNode)
		if err := g.AddNodeContext(ctx, contractNode); err != nil {
			return err
		}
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
		if contractType, _ := n.Meta[basetypes.MetaContractType].(string); contractType != string(contractmodel.ContractHTTP) {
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
		return graph_store.ReadAllNodesStrict(ctx, g)
	}
	return graph_store.ReadNodesByQueryStrict(ctx, g, graph_store.NodeQuery{RepoPrefixes: []string{repoPrefix}})
}

// findRailsActionNodes retains all matching actions within the route's proven scope.
func findRailsActionNodes(nodes []*basetypes.Node, route *basetypes.Node, controller, action string) []*basetypes.Node {
	if route == nil || route.ScopeID == "" || controller == "" || action == "" {
		return nil
	}
	controllerClass := railsControllerClass(controller)
	controllerFile := railsControllerFile(controller)
	var result []*basetypes.Node
	for _, n := range nodes {
		if n == nil || n.Name != action || !sameRouteScope(route, n) {
			continue
		}
		if n.Kind != basetypes.KindMethod && n.Kind != basetypes.KindFunction {
			continue
		}
		if n.QualName == controllerClass+"."+action || n.TypeName == controllerClass ||
			n.FilePath == controllerFile || strings.HasSuffix(n.FilePath, "/"+controllerFile) {
			result = appendUniqueRouteNodes(result, n)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
func addHandlerProvideEdge(ctx context.Context, g graph_store.ContextGraphWriter, actionNode, contractNode *basetypes.Node) error {
	origin := contractOrigin(contractNode)
	edge := &basetypes.Edge{
		From:       actionNode.ID,
		To:         contractNode.ID,
		Kind:       basetypes.EdgeProvides,
		SourceFile: contractNode.FilePath,
		Line:       contractNode.StartLine,
		SourceCol:  contractNode.StartCol,
		Origin:     origin,
		Vias:       []string{basetypes.ViaContracts},
		Meta: map[string]any{
			basetypes.MetaContractID:     contractNode.Meta[basetypes.MetaContractID],
			basetypes.MetaContractNodeID: contractNode.ID,
			basetypes.MetaType:           string(contractmodel.ContractHTTP),
			basetypes.MetaRole:           string(contractmodel.RoleProvider),
		},
	}
	contractID, _ := contractNode.Meta[basetypes.MetaContractID].(string)
	edge.Meta = basetypes.ApplyFrameworkBinding(edge.Meta,
		basetypes.NewAuthoritativeRouteBinding(contractNode.FilePath, contractNode.StartLine, contractID, contractNode.ID, actionNode.ID))
	edge.NormalizeEdge()
	// The contract node identifies a registration occurrence. Reuse its original
	// relation instead of inventing a second occurrence at a different column.
	existing, err := graph_store.ReadInEdgesStrict(ctx, g, contractNode.ID)
	if err != nil {
		return err
	}
	var replacements []graph_store.EdgeReindex
	for _, previous := range existing {
		if previous.Kind != basetypes.EdgeProvides || previous.From != actionNode.ID || previous.SourceFile != contractNode.FilePath || previous.Line != contractNode.StartLine {
			continue
		}
		if binding, ok := basetypes.FrameworkBindingFromMeta(previous.Meta); ok && binding.HasRouteIdentity() && binding.SourceContractID == contractNode.ID && binding.TargetCallableID == actionNode.ID {
			return nil
		}
		copy := graphcopy.CloneEdge(previous)
		for key, value := range edge.Meta {
			if copy.Meta == nil {
				copy.Meta = make(map[string]any)
			}
			copy.Meta[key] = value
		}
		key := basetypes.EdgeKeyOf(previous)
		replacements = append(replacements, graph_store.EdgeReindex{Edge: copy, OldKey: &key})
	}
	if len(replacements) > 0 {
		return g.ReindexEdgesContext(ctx, replacements)
	}
	return g.AddEdgeContext(ctx, edge)
}
func contractOrigin(n *basetypes.Node) string {
	if n == nil || n.Meta == nil {
		return basetypes.OriginTextMatched
	}
	if origin, ok := n.Meta[basetypes.MetaContractOrigin].(string); ok && origin != "" {
		return origin
	}
	return basetypes.OriginTextMatched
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
