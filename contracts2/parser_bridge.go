// Package contracts2 提供从 parser 产出构建 Contract 的构造器函数。
// 主入口已移至 synthesize.go (SynthesizeFromParser)。
package contracts2

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// httpContractFromEvent 从 route 事件构建 HTTP Contract
func httpContractFromEvent(n *basetypes.Node, symbolID, filePath string) *Contract {
	path, _ := n.Meta[basetypes.MetaPath].(string)
	if path == "" {
		return nil
	}
	method, _ := n.Meta[basetypes.MetaHTTPMethod].(string)
	if method == "" {
		method = "ANY"
	}
	framework, _ := n.Meta[basetypes.MetaFramework].(string)
	contractID, _ := n.Meta[basetypes.MetaContractID].(string)
	if contractID == "" {
		cid, _, _ := MakeHTTPContractID(method, path)
		contractID = cid
	}
	meta := map[string]any{
		"path":      path,
		"method":    method,
		"framework": framework,
		"language":  languageForFramework(framework),
	}
	if params, ok := n.Meta[basetypes.MetaPathParams].([]string); ok {
		meta["path_params"] = params
	}
	return &Contract{ID: contractID, Type: ContractHTTP, Role: RoleProvider,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine, Meta: meta, Confidence: 0.9}
}

// topicContractFromEvent 从 pubsub 事件构建 Topic Contract
func topicContractFromEvent(n *basetypes.Node, symbolID, filePath string) *Contract {
	topic, _ := n.Meta[basetypes.MetaTopic].(string)
	if topic == "" {
		return nil
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	method, _ := n.Meta[basetypes.MetaMethod].(string)
	transport, _ := n.Meta[basetypes.MetaTransport].(string)
	contractID := MakeContractID(ContractTopic, topic, method, "", transport)
	contractRole := RoleProvider
	if role == pubsubRoleSubscribeStr {
		contractRole = RoleConsumer
	}
	return &Contract{ID: contractID, Type: ContractTopic, Role: contractRole,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"topic": topic, "transport": transport, "language": "go"},
		Confidence: 0.85}
}

// wsContractFromEvent 从 websocket 事件构建 WS Contract
func wsContractFromEvent(n *basetypes.Node, symbolID, filePath string) *Contract {
	event, _ := n.Meta["event"].(string)
	if event == "" {
		event = n.Name
	}
	contractID := MakeContractID(ContractWS, event, "", "", "")
	return &Contract{ID: contractID, Type: ContractWS, Role: RoleProvider,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"event": event, "language": "go"}, Confidence: 0.85}
}

// envContractFromConfigNode 从 KindConfigKey 节点构建 Env Contract（供 synthesize.go 调用）
func envContractFromConfigNode(n *basetypes.Node, symbolID, filePath string) *Contract {
	key, _ := n.Meta[basetypes.MetaKey].(string)
	if key == "" {
		key = n.Name
	}
	source, _ := n.Meta[basetypes.MetaSource].(string)
	contractID := MakeContractID(ContractEnv, key, "", "", source)
	return &Contract{ID: contractID, Type: ContractEnv, Role: RoleConsumer,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"key": key, "source": source, "language": n.Language},
		Confidence: 0.85}
}

// diContractFromEvent 从 DI 事件构建 DI Contract
func diContractFromEvent(n *basetypes.Node, symbolID, filePath string) *Contract {
	token, _ := n.Meta[basetypes.MetaDIToken].(string)
	if token == "" {
		token = n.Name
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	contractRole := RoleProvider
	if role == "consumer" {
		contractRole = RoleConsumer
	}
	contractID := MakeContractID(ContractDI, token, "", "", "")
	return &Contract{ID: contractID, Type: ContractDI, Role: contractRole,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{"token": token, "language": n.Language},
		Confidence: 0.9}
}

const pubsubRoleSubscribeStr = "subscribe"

// languageForFramework 从框架名推断语言
func languageForFramework(framework string) string {
	switch framework {
	case "gin", "echo", "chi", "fiber", "net/http":
		return "go"
	case "express", "fastify", "hapi", "nestjs":
		return "typescript"
	case "flask", "fastapi", "django":
		return "python"
	case "spring", "spring-boot":
		return "java"
	case "axum", "actix", "rocket":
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

// extractHTTPMethodFromHelper 从 helper 字符串提取 HTTP method
func extractHTTPMethodFromHelper(helper string) string {
	lower := strings.ToLower(helper)
	switch {
	case strings.Contains(lower, ".get") || strings.HasSuffix(helper, "GetAsync"):
		return "GET"
	case strings.Contains(lower, ".post") || strings.HasSuffix(helper, "PostAsync"):
		return "POST"
	case strings.Contains(lower, ".put") || strings.HasSuffix(helper, "PutAsync"):
		return "PUT"
	case strings.Contains(lower, ".delete") || strings.HasSuffix(helper, "DeleteAsync"):
		return "DELETE"
	case strings.Contains(lower, ".patch"):
		return "PATCH"
	}
	return "GET"
}
