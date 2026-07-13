package openapi_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/openapi"
)

// TestOpenAPIExtractor_YAML 验证 OpenAPI YAML 规范提取。
func TestOpenAPIExtractor_YAML(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		src      []byte
		wantLen  int
		wantOp   string
	}{
		{
			name:     "yaml spec with two paths",
			filePath: "api.yaml",
			src: []byte(`openapi: 3.0.0
paths:
  /users:
    get:
      operationId: listUsers
    post:
      operationId: createUser
  /items:
    get:
      operationId: listItems
`),
			wantLen: 3,
			wantOp:  "listUsers",
		},
		{
			name:     "yml extension",
			filePath: "spec.yml",
			src: []byte(`paths:
  /health:
    get:
      operationId: healthCheck
`),
			wantLen: 1,
			wantOp:  "healthCheck",
		},
		{
			name:     "non-yaml file",
			filePath: "main.go",
			src:      []byte(`package main`),
			wantLen:  0,
		},
	}

	ext := &openapi.OpenAPIExtractor{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ext.Extract(tt.filePath, tt.src, nil, nil)
			if len(got) != tt.wantLen {
				t.Fatalf("expected %d contracts, got %d; details: %+v", tt.wantLen, len(got), got)
			}
			if tt.wantOp != "" {
				found := false
				for _, c := range got {
					if op, ok := c.Meta["operationId"].(string); ok && op == tt.wantOp {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("operationId %q not found in contracts", tt.wantOp)
				}
			}
			for _, c := range got {
				if c.Role != contracts2.RoleProvider {
					t.Errorf("role = %v, want provider", c.Role)
				}
				if c.Type != contracts2.ContractOpenAPI {
					t.Errorf("type = %v, want openapi", c.Type)
				}
				if _, ok := c.Meta["path"].(string); !ok {
					t.Errorf("meta.path missing")
				}
			}
		})
	}
}
