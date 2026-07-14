// Package synthesis — Layer 2: 从 parser 事件节点合成 Contract 写入 graph。
package synthesis

import (
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

// GraphStore 合约层需要的图存储接口
type GraphStore interface {
	AddNode(n *basetypes.Node)
	AddEdge(e *basetypes.Edge)
	GetNode(id string) *basetypes.Node
	GetOutEdges(nodeID string) []*basetypes.Edge
	AllNodes() []*basetypes.Node
	AllEdges() []*basetypes.Edge
}

// Synthesize 从 graph 中的 parser 事件节点合成 Contract 并写回 graph。
// 支持: route / pubsub / websocket / config / di 事件。
func Synthesize(g GraphStore, filePath string) int {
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

func contractFromEvent(n *basetypes.Node, symbolID, filePath string) *contracts3.Contract {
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

func httpContract(n *basetypes.Node, symbolID, filePath string) *contracts3.Contract {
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
		cid, _, _ = contracts3.MakeHTTPContractID(method, path)
	}
	meta := map[string]any{"path": path, "method": method, "framework": fw, "language": langForFW(fw)}
	if params, ok := n.Meta[basetypes.MetaPathParams].([]string); ok {
		meta["path_params"] = params
	}
	return &contracts3.Contract{ID: cid, Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine, Meta: meta, Confidence: 0.9}
}

func topicContract(n *basetypes.Node, symbolID, filePath string) *contracts3.Contract {
	topic, _ := n.Meta[basetypes.MetaTopic].(string)
	if topic == "" {
		return nil
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	method, _ := n.Meta[basetypes.MetaMethod].(string)
	transport, _ := n.Meta[basetypes.MetaTransport].(string)
	cid := contracts3.MakeContractID(contracts3.ContractTopic, topic, method, "", transport)
	cr := contracts3.RoleProvider
	if role == "subscribe" {
		cr = contracts3.RoleConsumer
	}
	return &contracts3.Contract{ID: cid, Type: contracts3.ContractTopic, Role: cr,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"topic": topic, "transport": transport}, Confidence: 0.85}
}

func wsContract(n *basetypes.Node, symbolID, filePath string) *contracts3.Contract {
	path, _ := n.Meta[basetypes.MetaPath].(string)
	if path == "" {
		path = n.Name
	}
	return &contracts3.Contract{ID: contracts3.MakeContractID(contracts3.ContractWS, path, "", "", ""),
		Type: contracts3.ContractWS, Role: contracts3.RoleProvider,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"event": path}, Confidence: 0.85}
}

func diContract(n *basetypes.Node, symbolID, filePath string) *contracts3.Contract {
	tok, _ := n.Meta[basetypes.MetaDIToken].(string)
	if tok == "" {
		tok = n.Name
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	cr := contracts3.RoleProvider
	if role == "consumer" {
		cr = contracts3.RoleConsumer
	}
	return &contracts3.Contract{ID: contracts3.MakeContractID(contracts3.ContractDI, tok, "", "", ""),
		Type: contracts3.ContractDI, Role: cr,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"token": tok}, Confidence: 0.9}
}

func envContractFromConfigKey(n *basetypes.Node, symbolID, filePath string) *contracts3.Contract {
	key, _ := n.Meta[basetypes.MetaKey].(string)
	if key == "" {
		key = n.Name
	}
	src, _ := n.Meta[basetypes.MetaSource].(string)
	return &contracts3.Contract{ID: contracts3.MakeContractID(contracts3.ContractEnv, key, "", "", src),
		Type: contracts3.ContractEnv, Role: contracts3.RoleConsumer,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"key": key, "source": src}, Confidence: 0.85}
}

// CommitContract writes a Contract to the graph as a KindContract node + edges.
func CommitContract(g GraphStore, c *contracts3.Contract) {
	if c == nil || c.ID == "" || g.GetNode(c.ID) != nil {
		return
	}
	g.AddNode(&basetypes.Node{
		ID: c.ID, Kind: basetypes.KindContract, Name: c.ID, FilePath: c.FilePath, Language: "contract",
		Meta: map[string]any{"type": string(c.Type), "role": string(c.Role),
			"symbol_id": c.SymbolID, "line": c.Line, "confidence": c.Confidence, "contract_meta": c.Meta},
	})
	if c.SymbolID == "" {
		return
	}
	ek := basetypes.EdgeConsumes
	if c.Role == contracts3.RoleProvider {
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
