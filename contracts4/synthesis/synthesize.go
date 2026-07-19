// Package synthesis — Layer 2: 从 parser 事件节点合成 Contract 写入 graph。
package synthesis

import (
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// Synthesize 从 graph 中的 parser 事件节点合成 Contract 并写回 graph。
// 支持: route / pubsub / websocket / config / di 事件。
func Synthesize(g memstore.Store, filePath string) int {
	nodes := g.AllNodes()
	edges := g.AllEdges()
	symbolByEvent := make(map[string]string)
	for _, e := range edges {
		if e.Kind == basetypes.EdgeEmits || e.Kind == basetypes.EdgeDefines {
			symbolByEvent[e.To] = e.From
		}
	}
	count := 0
	for _, n := range nodes {
		if n.Kind == basetypes.KindEvent {
			if c := contractFromEvent(n, symbolByEvent[n.ID], filePath); c != nil {
				CommitContract(g, c)
				count++
			}
		}
		if n.Kind == basetypes.KindConfigKey {
			if c := envContractFromConfigKey(n, symbolByEvent[n.ID], filePath); c != nil {
				CommitContract(g, c)
				count++
			}
		}
	}
	return count
}

func contractFromEvent(n *basetypes.Node, symbolID, filePath string) *model.Contract {
	ek, _ := n.Meta[basetypes.MetaEventKind].(string)
	switch ek {
	case "route":
		return httpContract(n, symbolID, filePath)
	case "pubsub":
		return topicContract(n, symbolID, filePath)
	case "websocket":
		return wsContract(n, symbolID, filePath)
	case "di":
		return diContract(n, symbolID, filePath)
	}
	return nil
}

func httpContract(n *basetypes.Node, symbolID, filePath string) *model.Contract {
	path, _ := n.Meta[basetypes.MetaPath].(string)
	if path == "" {
		return nil
	}
	method, _ := n.Meta[basetypes.MetaHTTPMethod].(string)
	if method == "" {
		method = "ANY"
	}
	fw, _ := n.Meta[basetypes.MetaFramework].(string)
	cid, _ := n.Meta[basetypes.MetaContractID].(string)
	if cid == "" {
		cid, _, _ = model.MakeHTTPContractID(method, path)
	}
	meta := map[string]any{"path": path, "method": method, "framework": fw, "language": langForFW(fw)}
	if params, ok := n.Meta[basetypes.MetaPathParams].([]string); ok {
		meta[basetypes.MetaPathParams] = params
	}
	return &model.Contract{ID: cid, Type: model.ContractHTTP, Role: model.RoleProvider,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine, Meta: meta, Confidence: 0.9}
}

func topicContract(n *basetypes.Node, symbolID, filePath string) *model.Contract {
	topic, _ := n.Meta[basetypes.MetaTopic].(string)
	if topic == "" {
		return nil
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	method, _ := n.Meta[basetypes.MetaMethod].(string)
	transport, _ := n.Meta[basetypes.MetaTransport].(string)
	cid := model.MakeContractID(model.ContractTopic, topic, method, "", transport)
	cr := model.RoleProvider
	if role == "subscribe" {
		cr = model.RoleConsumer
	}
	return &model.Contract{ID: cid, Type: model.ContractTopic, Role: cr,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaTopic: topic, basetypes.MetaTransport: transport}, Confidence: 0.85}
}

func wsContract(n *basetypes.Node, symbolID, filePath string) *model.Contract {
	path, _ := n.Meta[basetypes.MetaPath].(string)
	if path == "" {
		path = n.Name
	}
	return &model.Contract{ID: model.MakeContractID(model.ContractWS, path, "", "", ""),
		Type: model.ContractWS, Role: model.RoleProvider,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaEvent: path}, Confidence: 0.85}
}

func diContract(n *basetypes.Node, symbolID, filePath string) *model.Contract {
	tok, _ := n.Meta[basetypes.MetaDIToken].(string)
	if tok == "" {
		tok = n.Name
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	cr := model.RoleProvider
	if role == "consumer" {
		cr = model.RoleConsumer
	}
	return &model.Contract{ID: model.MakeContractID(model.ContractDI, tok, "", "", ""),
		Type: model.ContractDI, Role: cr,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaToken: tok}, Confidence: 0.9}
}

func envContractFromConfigKey(n *basetypes.Node, symbolID, filePath string) *model.Contract {
	key, _ := n.Meta[basetypes.MetaKey].(string)
	if key == "" {
		key = n.Name
	}
	src, _ := n.Meta[basetypes.MetaSource].(string)
	return &model.Contract{ID: model.MakeContractID(model.ContractEnv, key, "", "", src),
		Type: model.ContractEnv, Role: model.RoleConsumer,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaKey: key, basetypes.MetaSource: src}, Confidence: 0.85}
}

// CommitContract writes a Contract to the graph as a KindContract node + edges.
func CommitContract(g memstore.Store, c *model.Contract) {
	if c == nil || c.ID == "" || g.GetNode(c.ID) != nil {
		return
	}
	g.AddNode(&basetypes.Node{
		ID: c.ID, Kind: basetypes.KindContract, Name: c.ID, FilePath: c.FilePath, Language: "contract",
		Meta: map[string]any{basetypes.MetaType: string(c.Type), basetypes.MetaRole: string(c.Role),
			basetypes.MetaSymbolID: c.SymbolID, basetypes.MetaLine: c.Line, basetypes.MetaConfidence: c.Confidence, basetypes.MetaContractMeta: c.Meta},
	})
	if c.SymbolID == "" {
		return
	}
	ek := basetypes.EdgeConsumes
	if c.Role == model.RoleProvider {
		ek = basetypes.EdgeProvides
	}
	g.AddEdge(&basetypes.Edge{From: c.SymbolID, To: c.ID, Kind: ek, SourceFile: c.FilePath, Line: c.Line})
}

func langForFW(fw string) string {
	switch fw {
	case "gin", "echo", "chi", "fiber":
		return "go"
	case "express", "fastify", "hapi", "nestjs":
		return "typescript"
	case "flask", "fastapi", "django":
		return "python"
	case "spring":
		return "java"
	case "axum", "actix":
		return "rust"
	case "aspnet":
		return "csharp"
	case "laravel":
		return "php"
	case "rails":
		return "ruby"
	}
	return ""
}
