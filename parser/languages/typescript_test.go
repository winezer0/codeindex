package languages

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
)

func TestTSExtractor_Function(t *testing.T) {
	src := []byte(`function greet(name: string): string {
  return "Hello " + name;
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("app.ts", src)
	require.NoError(t, err)

	funcs := nodesOfKind(result.Nodes, basetypes.KindFunction)
	require.Len(t, funcs, 1)
	assert.Equal(t, "greet", funcs[0].Name)
}

func TestTSExtractor_ArrowFunction(t *testing.T) {
	src := []byte(`const handler = () => {
  console.log("hello");
};
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("app.ts", src)
	require.NoError(t, err)

	funcs := nodesOfKind(result.Nodes, basetypes.KindFunction)
	require.Len(t, funcs, 1)
	assert.Equal(t, "handler", funcs[0].Name)
}

func TestTSExtractor_Class(t *testing.T) {
	src := []byte(`class UserService {
  getUser(id: string) {
    return {};
  }
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("service.ts", src)
	require.NoError(t, err)

	types := nodesOfKind(result.Nodes, basetypes.KindType)
	require.Len(t, types, 1)
	assert.Equal(t, "UserService", types[0].Name)

	methods := nodesOfKind(result.Nodes, basetypes.KindMethod)
	require.Len(t, methods, 1)
	assert.Equal(t, "getUser", methods[0].Name)
}

func TestTSExtractor_Interface(t *testing.T) {
	src := []byte(`interface Config {
  port: number;
  host: string;
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("types.ts", src)
	require.NoError(t, err)

	ifaces := nodesOfKind(result.Nodes, basetypes.KindInterface)
	require.Len(t, ifaces, 1)
	assert.Equal(t, "Config", ifaces[0].Name)
}

func TestTSExtractor_Variables(t *testing.T) {
	src := []byte(`const API_URL = "https://api.example.com";
let count = 0;
export const MAX_RETRIES = 3;
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("config.ts", src)
	require.NoError(t, err)

	vars := nodesOfKind(result.Nodes, basetypes.KindVariable)
	assert.GreaterOrEqual(t, len(vars), 2)
}

func TestTSExtractor_Enum(t *testing.T) {
	src := []byte(`export enum KeybindingWeight {
    EditorCore = 0,
    EditorContrib = 100,
    WorkbenchContrib = 200,
    BuiltinExtension = 300,
    ExternalExtension = 400
}

enum Simple {
    A,
    B,
    C
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("weights.ts", src)
	require.NoError(t, err)

	enumNames := map[string]bool{}
	for _, n := range result.Nodes {
		if n.Kind == basetypes.KindType && n.Meta != nil && n.Meta["kind"] == "enum" {
			enumNames[n.Name] = true
		}
	}
	assert.Equal(t, map[string]bool{"KeybindingWeight": true, "Simple": true}, enumNames)

	memberCount := 0
	byReceiver := map[string]int{}
	for _, n := range result.Nodes {
		if n.Kind == basetypes.KindVariable && n.Meta != nil && n.Meta["kind"] == "enum_member" {
			memberCount++
			if recv, ok := n.Meta["receiver"].(string); ok {
				byReceiver[recv]++
			}
		}
	}
	assert.Equal(t, 8, memberCount)
	assert.Equal(t, 5, byReceiver["KeybindingWeight"])
	assert.Equal(t, 3, byReceiver["Simple"])
}

func TestTSExtractor_ClassProperties(t *testing.T) {
	src := []byte(`class Server {
    public readonly port: number = 8080;
    private _connections: number = 0;
    protected logger: Logger;

    start() {}
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("server.ts", src)
	require.NoError(t, err)

	props := map[string]bool{}
	for _, n := range result.Nodes {
		if n.Kind == basetypes.KindVariable && n.Meta != nil && n.Meta["kind"] == "class_property" {
			props[n.Name] = true
		}
	}
	assert.Equal(t, map[string]bool{"port": true, "_connections": true, "logger": true}, props)
}

func TestTSExtractor_InterfaceMethods(t *testing.T) {
	src := []byte(`interface Repository {
    findById(id: string): User;
    save(user: User): void;
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("repo.ts", src)
	require.NoError(t, err)

	ifaces := nodesOfKind(result.Nodes, basetypes.KindInterface)
	require.Len(t, ifaces, 1)
	methods, ok := ifaces[0].Meta["methods"].([]string)
	require.True(t, ok)
	assert.Contains(t, methods, "findById")
	assert.Contains(t, methods, "save")
}

func TestTSExtractor_Imports(t *testing.T) {
	src := []byte(`import { Router } from 'express';
import axios from 'axios';
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("app.ts", src)
	require.NoError(t, err)

	imports := edgesOfKind(result.Edges, basetypes.EdgeImports)
	require.Len(t, imports, 3)
	if importEdge(result, basetypes.EdgeImports, "unresolved::import::express::Router") == nil {
		t.Error("missing per-binding import edge for Router")
	}
}

func TestTSExtractor_ExtendsWithImplements(t *testing.T) {
	src := []byte(`class InterfaceImpl extends BaseClass implements IVulnInterface {
  process() {
    return 1;
  }
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("InterfaceImpl.ts", src)
	require.NoError(t, err)

	edgeKinds := map[string]int{}
	for _, edge := range result.Edges {
		edgeKinds[string(edge.Kind)]++
	}
	assert.Equal(t, 1, edgeKinds["extends"])
	assert.Equal(t, 1, edgeKinds["implements"])

	var foundExtends, foundImplements bool
	for _, edge := range result.Edges {
		if string(edge.Kind) == "extends" {
			assert.Equal(t, "InterfaceImpl.ts::InterfaceImpl", edge.From)
			assert.Equal(t, "unresolved::BaseClass", edge.To)
			foundExtends = true
		}
		if string(edge.Kind) == "implements" {
			assert.Equal(t, "InterfaceImpl.ts::InterfaceImpl", edge.From)
			assert.Equal(t, "unresolved::IVulnInterface", edge.To)
			foundImplements = true
		}
	}
	assert.True(t, foundExtends, "应该找到extends边")
	assert.True(t, foundImplements, "应该找到implements边")
}

func TestTSExtractor_MultipleImplements(t *testing.T) {
	src := []byte(`class MultiImpl implements Interface1, Interface2, Interface3 {
  method1() {}
  method2() {}
  method3() {}
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("MultiImpl.ts", src)
	require.NoError(t, err)

	implementsTargets := map[string]bool{}
	for _, edge := range result.Edges {
		if string(edge.Kind) == "implements" {
			assert.Equal(t, "MultiImpl.ts::MultiImpl", edge.From)
			implementsTargets[edge.To] = true
		}
	}
	assert.Equal(t, map[string]bool{
		"unresolved::Interface1": true,
		"unresolved::Interface2": true,
		"unresolved::Interface3": true,
	}, implementsTargets)
}

func TestTSExtractor_TypeEnv_ExplicitType(t *testing.T) {
	src := []byte(`
class UserService {
  save() {}
}

function main() {
  const svc: UserService = new UserService();
  svc.save();
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("app.ts", src)
	require.NoError(t, err)

	calls := edgesOfKind(result.Edges, basetypes.EdgeCalls)
	var saveCall *basetypes.Edge
	for _, c := range calls {
		if strings.HasSuffix(c.To, "save") {
			saveCall = c
			break
		}
	}
	require.NotNil(t, saveCall, "expected a call edge to save")
	require.NotNil(t, saveCall.Meta, "expected Meta on save call edge")
	assert.Equal(t, "UserService", saveCall.Meta["receiver_type"])
}

func TestTSExtractor_TypeEnv_NewExpression(t *testing.T) {
	src := []byte(`
class Client {
  connect() {}
}

function main() {
  const client = new Client();
  client.connect();
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("app.ts", src)
	require.NoError(t, err)

	calls := edgesOfKind(result.Edges, basetypes.EdgeCalls)
	var connectCall *basetypes.Edge
	for _, c := range calls {
		if strings.HasSuffix(c.To, "connect") {
			connectCall = c
			break
		}
	}
	require.NotNil(t, connectCall)
	require.NotNil(t, connectCall.Meta)
	assert.Equal(t, "Client", connectCall.Meta["receiver_type"])
}

func TestTSExtractor_TypeEnv_Unknown(t *testing.T) {
	src := []byte(`
function getService() { return null; }

function main() {
  const svc = getService();
  svc.process();
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("app.ts", src)
	require.NoError(t, err)

	calls := edgesOfKind(result.Edges, basetypes.EdgeCalls)
	var processCall *basetypes.Edge
	for _, c := range calls {
		if strings.HasSuffix(c.To, "process") {
			processCall = c
			break
		}
	}
	require.NotNil(t, processCall)
	if processCall.Meta != nil {
		_, hasReceiver := processCall.Meta["receiver_type"]
		assert.False(t, hasReceiver)
	}
}
