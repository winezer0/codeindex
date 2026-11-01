package synthesis

import (
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

func fromParserEvents(input Input) []contractmodel.Contract {
	providerByEvent := make(map[string][]string)
	registrationByEvent := make(map[string]string)
	nodesByID := make(map[string]*basetypes.Node, len(input.Nodes))
	for _, node := range input.Nodes {
		if node != nil {
			nodesByID[node.ID] = node
		}
	}
	for _, e := range input.Edges {
		if e == nil {
			continue
		}
		switch e.Kind {
		case basetypes.EdgeProvides:
			providerByEvent[e.To] = appendUniqueString(providerByEvent[e.To], e.From)
		case basetypes.EdgeEmits, basetypes.EdgeDefines:
			if _, exists := registrationByEvent[e.To]; !exists {
				registrationByEvent[e.To] = e.From
			}
		}
	}
	eventLines := eventRegistrationLines(input.Edges)
	var out []contractmodel.Contract
	for _, n := range input.Nodes {
		if n == nil {
			continue
		}
		if n.Kind == basetypes.KindEvent && !isPubSubEvent(n) {
			eventNode := supplementEventLine(n, eventLines)
			symbolID := routeSymbolID(eventNode, providerByEvent[n.ID], registrationByEvent[n.ID], input.Nodes)
			if c := contractFromEvent(eventNode, symbolID, input.FilePath); c != nil {
				if isRouteEvent(eventNode) && len(providerByEvent[n.ID]) > 1 {
					c.Meta[basetypes.MetaRouterDiagnostics] = []string{basetypes.RouterDiagnosticAmbiguousHandler}
					c.Meta[basetypes.MetaRouterCandidateIDs] = providerByEvent[n.ID]
				}
				out = append(out, *c)
			}
		}
		if n.Kind == basetypes.KindConfigKey {
			if c := envContractFromConfigKey(n, registrationByEvent[n.ID], input.FilePath); c != nil {
				out = append(out, *c)
			}
		}
	}
	for _, edge := range input.Edges {
		if edge == nil || (edge.Kind != basetypes.EdgeEmits && edge.Kind != basetypes.EdgeListensOn) {
			continue
		}
		event := nodesByID[edge.To]
		if !isPubSubEvent(event) {
			continue
		}
		if contract := topicContractFromEdge(event, edge, input.FilePath); contract != nil {
			out = append(out, *contract)
		}
	}
	return out
}

// eventRegistrationLines indexes positive registration locations by event node ID.
func eventRegistrationLines(edges []*basetypes.Edge) map[string]int {
	lines := make(map[string]int)
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeDefines, basetypes.EdgeEmits, basetypes.EdgeProvides} {
		for _, edge := range edges {
			if edge == nil || edge.To == "" || edge.Line <= 0 || edge.Kind != kind {
				continue
			}
			if _, exists := lines[edge.To]; !exists {
				lines[edge.To] = edge.Line
			}
		}
	}
	return lines
}

// supplementEventLine recovers a missing route or WebSocket location from metadata or registration edges.
func supplementEventLine(node *basetypes.Node, eventLines map[string]int) *basetypes.Node {
	if (!isRouteEvent(node) && !isWebSocketEvent(node)) || node.StartLine > 0 {
		return node
	}
	line := 0
	if node.Meta != nil {
		switch value := node.Meta[basetypes.MetaLine].(type) {
		case int:
			line = value
		case int32:
			line = int(value)
		case int64:
			line = int(value)
		case float64:
			line = int(value)
		}
	}
	if line <= 0 {
		line = eventLines[node.ID]
	}
	if line <= 0 {
		return node
	}
	copy := *node
	copy.StartLine = line
	if copy.EndLine <= 0 {
		copy.EndLine = line
	}
	return &copy
}

// routeSymbolID selects a confirmed route handler without falling back to the registration function.
func routeSymbolID(event *basetypes.Node, providerIDs []string, registrationID string, nodes []*basetypes.Node) string {
	if event != nil && event.Meta[basetypes.MetaRole] == basetypes.ContractRoleConsumer {
		return registrationID
	}
	if event == nil || !isRouteEvent(event) {
		return registrationID
	}
	if len(providerIDs) == 1 {
		return providerIDs[0]
	}
	if len(providerIDs) > 1 {
		if endpoint := routeEndpointSymbolID(event, providerIDs, nodes); endpoint != "" {
			return endpoint
		}
		return ""
	}
	handlers := routeHandlerCandidates(event)
	if len(handlers) == 0 {
		return ""
	}
	if len(handlers) > 1 {
		return ""
	}
	for _, handler := range handlers {
		if node := findRouteHandlerNode(nodes, handler); node != nil {
			return node.ID
		}
	}
	return ""
}

// routeEndpointSymbolID selects the last confirmed route callback as the endpoint handler.
func routeEndpointSymbolID(event *basetypes.Node, providerIDs []string, nodes []*basetypes.Node) string {
	handlers := routeHandlerCandidates(event)
	for index := len(handlers) - 1; index >= 0; index-- {
		candidate := findRouteHandlerNode(nodes, handlers[index])
		if candidate == nil || !containsString(providerIDs, candidate.ID) {
			continue
		}
		return candidate.ID
	}
	return ""
}

// containsString reports whether target occurs in values.
func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// appendUniqueString appends a non-empty candidate without changing discovery order.
func appendUniqueString(values []string, value string) []string {
	if value == "" {
		return values
	}
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// isRouteEvent reports whether a node contains an HTTP route event.
func isRouteEvent(node *basetypes.Node) bool {
	if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil {
		return false
	}
	kind, _ := node.Meta[basetypes.MetaEventKind].(string)
	return kind == basetypes.EventKindRoute
}

func isWebSocketEvent(node *basetypes.Node) bool {
	if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil {
		return false
	}
	kind, _ := node.Meta[basetypes.MetaEventKind].(string)
	return kind == basetypes.EventKindWebSocket
}

func isPubSubEvent(node *basetypes.Node) bool {
	if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil {
		return false
	}
	kind, _ := node.Meta[basetypes.MetaEventKind].(string)
	return kind == basetypes.EventKindPubSub
}

// routeHandlerCandidates reads handler names attached by a parser route extractor.
func routeHandlerCandidates(node *basetypes.Node) []string {
	if node == nil || node.Meta == nil {
		return nil
	}
	values, _ := node.Meta[basetypes.MetaRouteHandlers].([]string)
	return values
}

// findRouteHandlerNode resolves a local route handler candidate by name or qualified name.
func findRouteHandlerNode(nodes []*basetypes.Node, candidate string) *basetypes.Node {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return nil
	}
	shortName := candidate
	if index := strings.LastIndexByte(candidate, '.'); index >= 0 {
		shortName = candidate[index+1:]
	}
	var shortMatch *basetypes.Node
	shortMatches := 0
	for _, node := range nodes {
		if node == nil || !isCallableRouteNode(node) {
			continue
		}
		if node.ID == candidate || node.QualName == candidate || routeHandlerQualifiedName(node) == candidate {
			return node
		}
		if strings.Contains(candidate, ".") || node.Name != shortName {
			continue
		}
		shortMatch = node
		shortMatches++
	}
	if shortMatches == 1 {
		return shortMatch
	}
	return nil
}

// routeHandlerQualifiedName returns the best local qualified handler name.
func routeHandlerQualifiedName(node *basetypes.Node) string {
	if node == nil || node.Name == "" {
		return ""
	}
	if node.TypeName != "" {
		return node.TypeName + "." + node.Name
	}
	if node.PkgName != "" {
		return node.PkgName + "." + node.Name
	}
	return node.Name
}

// isCallableRouteNode reports whether a node can serve as a route handler.
func isCallableRouteNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	switch node.Kind {
	case basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure, basetypes.KindType:
		return true
	default:
		return false
	}
}
func contractFromEvent(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
	eventKind, _ := n.Meta[basetypes.MetaEventKind].(string)
	switch eventKind {
	case "route":
		return httpContract(n, symbolID, filePath)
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
	language := n.Language
	if language == "" {
		language = languageForFramework(framework)
	}
	meta := map[string]any{
		basetypes.MetaPath:       path,
		basetypes.MetaMethod:     method,
		basetypes.MetaFramework:  framework,
		basetypes.MetaLanguage:   language,
		basetypes.MetaContractID: contractID,
	}
	if params, ok := n.Meta[basetypes.MetaPathParams].([]string); ok {
		meta[basetypes.MetaPathParams] = params
	}
	if handlers, ok := n.Meta[basetypes.MetaRouteHandlers].([]string); ok && len(handlers) > 0 {
		meta[basetypes.MetaRouteHandlers] = handlers
	}
	copyRouterEventMeta(meta, n.Meta)
	for _, key := range []string{basetypes.MetaHTTPHost, basetypes.MetaHTTPExternal} {
		if value, ok := n.Meta[key]; ok {
			meta[key] = value
		}
	}
	role := contractmodel.RoleProvider
	if n.Meta[basetypes.MetaRole] == basetypes.ContractRoleConsumer {
		role = contractmodel.RoleConsumer
	}
	return &contractmodel.Contract{
		ID: contractID, Type: contractmodel.ContractHTTP, Role: role,
		SymbolID: symbolID, FilePath: filePath, Line: n.StartLine, Column: n.StartCol, Meta: meta, Origin: parserContractOrigin(n),
	}
}

// copyRouterEventMeta preserves single-file router facts needed by graph-wide context resolution.
func copyRouterEventMeta(target, source map[string]any) {
	for _, key := range []string{
		basetypes.MetaRouterOperation, basetypes.MetaRouterSymbol, basetypes.MetaRouterParent,
		basetypes.MetaRouterScopeID, basetypes.MetaRouterFrameworkProof, basetypes.MetaRouterRawPath,
		basetypes.MetaRouterResolutionState, basetypes.MetaRouteMiddlewares, basetypes.MetaRouteParticipants, basetypes.MetaRouteParticipantState, basetypes.MetaRouteParticipantAlternatives,
	} {
		if value, ok := source[key]; ok {
			target[key] = value
		}
	}
}
func topicContractFromEdge(n *basetypes.Node, edge *basetypes.Edge, filePath string) *contractmodel.Contract {
	if n == nil || edge == nil || edge.From == "" {
		return nil
	}
	topic, _ := n.Meta[basetypes.MetaTopic].(string)
	if topic == "" {
		return nil
	}
	role := basetypes.PubSubRoleUnknown
	switch edge.Kind {
	case basetypes.EdgeEmits:
		role = basetypes.PubSubRolePublish
	case basetypes.EdgeListensOn:
		role = basetypes.PubSubRoleSubscribe
	}
	method, _ := edge.Meta[basetypes.MetaMethod].(string)
	if method == "" {
		method, _ = n.Meta[basetypes.MetaMethod].(string)
	}
	transport, _ := edge.Meta[basetypes.MetaTransport].(string)
	if transport == "" {
		transport, _ = n.Meta[basetypes.MetaTransport].(string)
	}
	namespace, _ := n.Meta[basetypes.MetaTopicNamespace].(string)
	var contractRole contractmodel.Role
	switch role {
	case basetypes.PubSubRolePublish:
		contractRole = contractmodel.RoleProvider
	case basetypes.PubSubRoleSubscribe:
		contractRole = contractmodel.RoleConsumer
	default:
		return nil
	}
	contractID := graphrelations.BuildTopicContractID(transport, namespace, topic)
	return &contractmodel.Contract{
		ID:   contractID,
		Type: contractmodel.ContractTopic, Role: contractRole, SymbolID: edge.From,
		FilePath: filePath, Line: edge.Line, Origin: edge.Origin,
		Meta: map[string]any{
			basetypes.MetaTopic:          graphrelations.NormalizeTopicName(topic),
			basetypes.MetaTransport:      graphrelations.NormalizeTopicTransport(transport),
			basetypes.MetaTopicNamespace: strings.TrimSpace(namespace),
			basetypes.MetaMethod:         method,
			basetypes.MetaRole:           role,
			basetypes.MetaContractID:     contractID,
		},
	}
}
func wsContract(n *basetypes.Node, symbolID, filePath string) *contractmodel.Contract {
	path, _ := n.Meta[basetypes.MetaPath].(string)
	if path == "" {
		path = n.Name
	}
	// Registration calls may reference remote endpoints. A provider needs service evidence.
	if n.Meta[basetypes.MetaRole] != basetypes.ContractRoleProvider &&
		n.Meta[basetypes.MetaRouterFrameworkProof] == nil && len(routeHandlerCandidates(n)) == 0 {
		symbolID = ""
	}
	return &contractmodel.Contract{
		ID:   contractmodel.MakeContractID(contractmodel.ContractWS, path, "", "", ""),
		Type: contractmodel.ContractWS, Role: contractmodel.RoleProvider, SymbolID: symbolID,
		FilePath: filePath, Line: n.StartLine,
		Meta: map[string]any{basetypes.MetaEvent: path}, Origin: parserContractOrigin(n),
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
		Meta: map[string]any{basetypes.MetaToken: token}, Origin: parserContractOrigin(n),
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
		Meta: map[string]any{basetypes.MetaKey: key, basetypes.MetaSource: source}, Origin: parserContractOrigin(n),
	}
}
func parserContractOrigin(n *basetypes.Node) string {
	if n != nil && n.Meta != nil {
		if origin, _ := n.Meta[basetypes.MetaOrigin].(string); origin != "" {
			return origin
		}
		state, _ := n.Meta[basetypes.MetaRouterResolutionState].(string)
		switch state {
		case basetypes.RouterResolutionDynamic:
			return basetypes.OriginSpeculative
		case basetypes.RouterResolutionCandidate:
			return basetypes.OriginASTInferredFallback
		}
	}
	return basetypes.OriginASTResolved
}
func languageForFramework(framework string) string {
	switch framework {
	case basetypes.FrameworkGin, basetypes.FrameworkEcho, basetypes.FrameworkChi, basetypes.FrameworkFiber:
		return basetypes.LanguageGo
	case basetypes.FrameworkExpress, basetypes.FrameworkFastify, basetypes.FrameworkHapi, basetypes.FrameworkHono, basetypes.FrameworkNestJS, basetypes.FrameworkTRPC, basetypes.FrameworkNextJS:
		return basetypes.LanguageTypeScript
	case basetypes.FrameworkFlask, basetypes.FrameworkFastAPI, basetypes.FrameworkDjango:
		return basetypes.LanguagePython
	case basetypes.FrameworkSpring:
		return basetypes.LanguageJava
	case basetypes.FrameworkKtor:
		return basetypes.LanguageKotlin
	case basetypes.FrameworkAxum, basetypes.FrameworkActix:
		return basetypes.LanguageRust
	case basetypes.FrameworkASPNet:
		return basetypes.LanguageCSharp
	case basetypes.FrameworkLaravel, basetypes.FrameworkSymfony, basetypes.FrameworkThinkPHP:
		return basetypes.LanguagePHP
	case basetypes.FrameworkRails:
		return basetypes.LanguageRuby
	default:
		return ""
	}
}
