package synthesis

import (
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

func fromParserEvents(input Input) []contractmodel.Contract {
	symbolByEvent := make(map[string]string)
	for _, e := range input.Edges {
		if e == nil {
			continue
		}
		if e.Kind == basetypes.EdgeEmits || e.Kind == basetypes.EdgeDefines {
			symbolByEvent[e.To] = e.From
		}
	}

	var out []contractmodel.Contract
	for _, n := range input.Nodes {
		if n == nil {
			continue
		}
		if n.Kind == basetypes.KindEvent {
			if c := contractFromEvent(n, symbolByEvent[n.ID], input.FilePath); c != nil {
				out = append(out, *c)
			}
		}
		if n.Kind == basetypes.KindConfigKey {
			if c := envContractFromConfigKey(n, symbolByEvent[n.ID], input.FilePath); c != nil {
				out = append(out, *c)
			}
		}
	}
	return out
}

func contractFromEvent(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
	eventKind, _ := n.Meta[basetypes.MetaEventKind].(string)
	switch eventKind {
	case "route":
		return httpContract(n, symbolID, filePath)
	case "pubsub":
		return topicContract(n, symbolID, filePath)
	case "websocket":
		return wsContract(n, symbolID, filePath)
	case "di":
		return diContract(n, symbolID, filePath)
	default:
		return nil
	}
}

func httpContract(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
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
		contractID, _, _ = contractmodel.MakeHTTPContractID(method, path)
	}
	meta := map[string]any{
		basetypes.MetaPath:       path,
		basetypes.MetaMethod:     method,
		basetypes.MetaFramework:  framework,
		basetypes.MetaLanguage:   languageForFramework(framework),
		basetypes.MetaContractID: contractID,
	}
	if params, ok := n.Meta[basetypes.MetaPathParams].([]string); ok {
		meta[basetypes.MetaPathParams] = params
	}
	return &contractmodel.Contract{
		ID: contractID, Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine, Meta: meta, Confidence: 0.9,
	}
}

func topicContract(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
	topic, _ := n.Meta[basetypes.MetaTopic].(string)
	if topic == "" {
		return nil
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	method, _ := n.Meta[basetypes.MetaMethod].(string)
	transport, _ := n.Meta[basetypes.MetaTransport].(string)
	contractRole := contractmodel.RoleProvider
	if role == "subscribe" {
		contractRole = contractmodel.RoleConsumer
	}
	return &contractmodel.Contract{
		ID:   contractmodel.MakeContractID(contractmodel.ContractTopic, topic, method, "", transport),
		Type: contractmodel.ContractTopic, Role: contractRole, SymbolID: symbolID,
		FilePath: filePath, Line: n.StartLine, Confidence: 0.85,
		Meta: map[string]any{basetypes.MetaTopic: topic, basetypes.MetaTransport: transport},
	}
}

func wsContract(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
	path, _ := n.Meta[basetypes.MetaPath].(string)
	if path == "" {
		path = n.Name
	}
	return &contractmodel.Contract{
		ID:   contractmodel.MakeContractID(contractmodel.ContractWS, path, "", "", ""),
		Type: contractmodel.ContractWS, Role: contractmodel.RoleProvider, SymbolID: symbolID,
		FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaEvent: path}, Confidence: 0.85,
	}
}

func diContract(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
	token, _ := n.Meta[basetypes.MetaDIToken].(string)
	if token == "" {
		token = n.Name
	}
	role, _ := n.Meta[basetypes.MetaRole].(string)
	contractRole := contractmodel.RoleProvider
	if role == "consumer" {
		contractRole = contractmodel.RoleConsumer
	}
	return &contractmodel.Contract{
		ID:   contractmodel.MakeContractID(contractmodel.ContractDI, token, "", "", ""),
		Type: contractmodel.ContractDI, Role: contractRole, SymbolID: symbolID,
		FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaToken: token}, Confidence: 0.9,
	}
}

func envContractFromConfigKey(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
	key, _ := n.Meta[basetypes.MetaKey].(string)
	if key == "" {
		key = n.Name
	}
	source, _ := n.Meta[basetypes.MetaSource].(string)
	return &contractmodel.Contract{
		ID:   contractmodel.MakeContractID(contractmodel.ContractEnv, key, "", "", source),
		Type: contractmodel.ContractEnv, Role: contractmodel.RoleConsumer, SymbolID: symbolID,
		FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaKey: key, basetypes.MetaSource: source}, Confidence: 0.85,
	}
}

func languageForFramework(framework string) string {
	switch framework {
	case basetypes.FrameworkGin, basetypes.FrameworkEcho, basetypes.FrameworkChi, basetypes.FrameworkFiber:
		return basetypes.LanguageGo
	case basetypes.FrameworkExpress, basetypes.FrameworkFastify, basetypes.FrameworkHapi, basetypes.FrameworkNestJS:
		return basetypes.LanguageTypeScript
	case basetypes.FrameworkFlask, basetypes.FrameworkFastAPI, basetypes.FrameworkDjango:
		return basetypes.LanguagePython
	case basetypes.FrameworkSpring:
		return basetypes.LanguageJava
	case basetypes.FrameworkAxum, basetypes.FrameworkActix:
		return basetypes.LanguageRust
	case basetypes.FrameworkASPNet:
		return basetypes.LanguageCSharp
	case basetypes.FrameworkLaravel:
		return basetypes.LanguagePHP
	case basetypes.FrameworkRails:
		return basetypes.LanguageRuby
	default:
		return ""
	}
}
