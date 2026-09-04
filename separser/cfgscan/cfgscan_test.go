package cfgscan

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

type testExtractor interface {
	Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract
	SupportedLanguages() []string
}

func TestCfgScanExtractors(t *testing.T) {
	tests := []struct {
		name       string
		extractor  testExtractor
		filePath   string
		source     string
		wantID     string
		wantType   contractmodel.ContractType
		wantRole   contractmodel.Role
		wantMeta   map[string]any
		wantParams []string
	}{
		{
			name:      "Drupal routing yml",
			extractor: &DrupalExtractor{},
			filePath:  "example.routing.yml",
			source: `user_route:
  path: '/users/{id}'
  defaults:
    _controller: '\Drupal\user\Controller\UserController::view'
  methods: [GET]`,
			wantID:     "http::GET::/users/{p1}",
			wantType:   contractmodel.ContractHTTP,
			wantRole:   contractmodel.RoleProvider,
			wantMeta:   map[string]any{basetypes.MetaFramework: basetypes.FrameworkDrupal, basetypes.MetaController: `\Drupal\user\Controller\UserController::view`},
			wantParams: []string{"id"},
		},
		{
			name:      "Go module dependency",
			extractor: &GoModExtractor{},
			filePath:  "go.mod",
			source: `module example/app
require (
	github.com/gin-gonic/gin v1.10.0
)`,
			wantID:   "dependency::github.com/gin-gonic/gin::gin",
			wantType: contractmodel.ContractDependency,
			wantRole: contractmodel.RoleConsumer,
			wantMeta: map[string]any{basetypes.MetaModule: "github.com/gin-gonic/gin", basetypes.MetaVersion: "v1.10.0"},
		},
		{
			name:      "OpenAPI JSON",
			extractor: &OpenAPIExtractor{},
			filePath:  "openapi.json",
			source:    `{"openapi":"3.0.0","paths":{"/users/{id}":{"get":{"operationId":"getUser"}}}}`,
			wantID:    "http::get::/users/{p1}",
			wantType:  contractmodel.ContractOpenAPI,
			wantRole:  contractmodel.RoleProvider,
			wantMeta:  map[string]any{basetypes.MetaOperationID: "getUser", basetypes.MetaPath: "/users/{p1}"},
		},
		{
			name:      "OpenAPI YAML",
			extractor: &OpenAPIExtractor{},
			filePath:  "openapi.yaml",
			source: `openapi: 3.0.0
paths:
  /users:
    post:
      operationId: createUser`,
			wantID:   "http::post::/users",
			wantType: contractmodel.ContractOpenAPI,
			wantRole: contractmodel.RoleProvider,
			wantMeta: map[string]any{basetypes.MetaOperationID: "createUser", basetypes.MetaPath: "/users"},
		},
		{
			name:      "Play routes",
			extractor: &PlayExtractor{},
			filePath:  "conf/routes",
			source:    "GET     /users/:id     controllers.UserController.view(id: Long)",
			wantID:    "http::GET::/users/{p1}",
			wantType:  contractmodel.ContractHTTP,
			wantRole:  contractmodel.RoleProvider,
			wantMeta:  map[string]any{basetypes.MetaFramework: basetypes.FrameworkPlay, basetypes.MetaController: "controllers.UserController.view(id:"},
		},
		{
			name:       "Next app route file",
			extractor:  &FileBasedExtractor{},
			filePath:   "app/users/[id]/route.ts",
			source:     "export function GET() {}",
			wantID:     "http::ANY::/users/{p1}",
			wantType:   contractmodel.ContractHTTP,
			wantRole:   contractmodel.RoleProvider,
			wantMeta:   map[string]any{basetypes.MetaFramework: basetypes.FrameworkNextJSApp, basetypes.MetaFilePattern: "route"},
			wantParams: []string{"id"},
		},
		{
			name:      "Next pages API method inference",
			extractor: &FileBasedExtractor{},
			filePath:  "src/pages/api/users.ts",
			source:    "export default function handler(req, res) { if (req.method === 'GET') return res.json([]) }",
			wantID:    "http::GET::/api/users",
			wantType:  contractmodel.ContractHTTP,
			wantRole:  contractmodel.RoleProvider,
			wantMeta:  map[string]any{basetypes.MetaFramework: basetypes.FrameworkNextJSPages, basetypes.MetaFilePattern: "api"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.extractor.Extract(context.Background(), tt.filePath, []byte(tt.source), memstore.New())
			require.NotEmpty(t, got)
			require.Equal(t, tt.wantID, got[0].ID)
			require.Equal(t, tt.wantType, got[0].Type)
			require.Equal(t, tt.wantRole, got[0].Role)
			if tt.wantType == contractmodel.ContractHTTP || tt.wantType == contractmodel.ContractOpenAPI {
				require.Positive(t, got[0].Line)
			}
			for key, value := range tt.wantMeta {
				require.Equal(t, value, got[0].Meta[key])
			}
			if len(tt.wantParams) > 0 {
				require.Equal(t, tt.wantParams, got[0].Meta[basetypes.MetaPathParams])
			}
		})
	}
}
func TestCfgScanExtractors_NoMatch(t *testing.T) {
	tests := []struct {
		name      string
		extractor testExtractor
		filePath  string
		source    string
	}{
		{name: "Drupal non routing file", extractor: &DrupalExtractor{}, filePath: "services.yml", source: "services: {}"},
		{name: "GoMod wrong file", extractor: &GoModExtractor{}, filePath: "main.go", source: "package main"},
		{name: "OpenAPI invalid JSON", extractor: &OpenAPIExtractor{}, filePath: "openapi.json", source: "{invalid"},
		{name: "Play non routes file", extractor: &PlayExtractor{}, filePath: "application.conf", source: "play.http.secret.key=x"},
		{name: "File based unknown path", extractor: &FileBasedExtractor{}, filePath: "src/lib/user.ts", source: "export const x = 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.extractor.Extract(context.Background(), tt.filePath, []byte(tt.source), memstore.New())
			require.Empty(t, got)
		})
	}
}

func TestOpenAPIJSONRouteLineIsStableAndPointsToOperation(t *testing.T) {
	source := `{
  "openapi": "3.0.0",
  "paths": {
    "/z": {
      "post": {"operationId": "create"}
    },
    "/a": {
      "get": {"operationId": "list"}
    }
  }
}`
	got := (&OpenAPIExtractor{}).Extract(context.Background(), "openapi.json", []byte(source), memstore.New())
	require.Len(t, got, 2)
	require.Equal(t, "http::get::/a", got[0].ID)
	require.Equal(t, 8, got[0].Line)
	require.Equal(t, "http::post::/z", got[1].ID)
	require.Equal(t, 5, got[1].Line)
}
