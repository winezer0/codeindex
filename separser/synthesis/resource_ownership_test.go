package synthesis

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/python"
	"github.com/winezer0/parser/languages/typescript"
)

// TestResourceContractsDoNotAcquireCallerOwnership checks the complete extraction-to-synthesis boundary.
func TestResourceContractsDoNotAcquireCallerOwnership(t *testing.T) {
	tests := []struct {
		name, file, source string
		extractor          basetypes.Extractor
		role               string
		class              basetypes.ModuleClass
	}{
		{"python websocket reference", "client.py", "async def run():\n    await websocket_connect('wss://remote.example/ws')\n", python.NewPythonExtractor(), basetypes.ContractRoleProvider, basetypes.ModuleUnknown},
		{"typescript websocket reference", "client.ts", "function connect() { client.websocket('wss://remote.example/ws'); }", typescript.NewTypeScriptExtractor(), basetypes.ContractRoleProvider, basetypes.ModuleUnknown},
		{"typescript trpc consumer", "client.ts", "function load() { return trpc.app.user.useQuery(); }", typescript.NewTypeScriptExtractor(), basetypes.ContractRoleConsumer, basetypes.ModuleUnknown},
		{"fastapi websocket definition", "server.py", "from fastapi import FastAPI\napp = FastAPI()\n@app.websocket('/chat')\nasync def handle(ws):\n    await ws.accept()\n", python.NewPythonExtractor(), basetypes.ContractRoleProvider, basetypes.ModuleLocalProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := tt.extractor.Extract(tt.file, []byte(tt.source), &basetypes.ParserContext{Module: &basetypes.ModuleContext{ModuleClass: basetypes.ModuleLocalProject}})
			require.NoError(t, err)
			contracts := ExtractFile(context.Background(), Input{FilePath: tt.file, Source: []byte(tt.source), Language: tt.extractor.Language(), Nodes: result.Nodes, Edges: result.Edges}, nil)
			Append(result, contracts)
			var nodes []*basetypes.Node
			for _, node := range result.Nodes {
				if node.Kind == basetypes.KindContract {
					nodes = append(nodes, node)
				}
			}
			require.NotEmpty(t, nodes)
			for _, node := range nodes {
				require.Equal(t, tt.role, node.Meta[basetypes.MetaRole])
				require.Equal(t, tt.class, node.ModuleClass)
			}
		})
	}
}
