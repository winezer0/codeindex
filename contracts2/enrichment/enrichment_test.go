package enrichment_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/enrichment"
	"github.com/winezer0/parser/basetypes"
)

func TestEnrichHTTPContract_Gin(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantLen int
	}{
		{
			name: "gin_json_response_and_bind",
			src: `package handler

func GetUser(c *gin.Context) {
	var req UserRequest
	c.ShouldBindJSON(&req)
	c.JSON(200, UserResponse{ID: req.ID})
}`,
			wantLen: 3,
		},
		{
			name: "gin_with_http_status",
			src: `func ListUsers(c *gin.Context) {
	c.Bind(&query)
	c.JSON(http.StatusOK, users)
}`,
			wantLen: 2,
		},
		{
			name:    "empty_source",
			src:     "",
			wantLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &contracts2.Contract{
				ID:   "test/gin/1",
				Type: contracts2.ContractHTTP,
				Meta: map[string]any{"framework": "gin"},
			}
			enrichment.EnrichHTTPContract(c, []byte(tt.src), "go")

			if tt.wantLen == 0 {
				if _, ok := c.Meta["schema_hints"]; ok {
					t.Fatalf("expected no schema_hints, got present")
				}
				return
			}

			raw, ok := c.Meta["schema_hints"]
			if !ok {
				t.Fatal("expected schema_hints in Meta, got none")
			}
			hints, ok := raw.([]map[string]string)
			if !ok {
				t.Fatalf("expected []map[string]string, got %T", raw)
			}
			if len(hints) != tt.wantLen {
				t.Fatalf("expected %d hints, got %d: %+v", tt.wantLen, len(hints), hints)
			}
		})
	}
}

func TestEnrichHTTPContract_Express(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantLen int
	}{
		{
			name: "express_json_and_body",
			src: `function getUser(req, res) {
	const id = req.query.id;
	res.json({ id: id, name: "test" });
}`,
			wantLen: 2,
		},
		{
			name: "express_status_send",
			src: `function createUser(req, res) {
	const name = req.body.name;
	res.status(201).send({ name: name });
}`,
			wantLen: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &contracts2.Contract{
				ID:   "test/express/1",
				Type: contracts2.ContractHTTP,
				Meta: map[string]any{"framework": "express"},
			}
			enrichment.EnrichHTTPContract(c, []byte(tt.src), "ts")

			raw, ok := c.Meta["schema_hints"]
			if !ok {
				t.Fatal("expected schema_hints in Meta, got none")
			}
			hints, ok := raw.([]map[string]string)
			if !ok {
				t.Fatalf("expected []map[string]string, got %T", raw)
			}
			if len(hints) != tt.wantLen {
				t.Fatalf("expected %d hints, got %d: %+v", tt.wantLen, len(hints), hints)
			}
		})
	}
}

func TestEnrichHTTPContract_FastAPI(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantLen int
	}{
		{
			name: "fastapi_response_model",
			src: `@app.get("/users/{user_id}", response_model=UserResponse)
async def get_user(user_id: int):
    return UserResponse(id=user_id, name="test")
`,
			wantLen: 2,
		},
		{
			name: "fastapi_jsonify",
			src: `@app.get("/health")
async def health():
    return jsonify({"status": "ok"})
`,
			wantLen: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &contracts2.Contract{
				ID:   "test/fastapi/1",
				Type: contracts2.ContractHTTP,
				Meta: map[string]any{"framework": "fastapi"},
			}
			enrichment.EnrichHTTPContract(c, []byte(tt.src), "python")

			raw, ok := c.Meta["schema_hints"]
			if !ok {
				t.Fatal("expected schema_hints in Meta, got none")
			}
			hints, ok := raw.([]map[string]string)
			if !ok {
				t.Fatalf("expected []map[string]string, got %T", raw)
			}
			if len(hints) != tt.wantLen {
				t.Fatalf("expected %d hints, got %d: %+v", tt.wantLen, len(hints), hints)
			}
		})
	}
}

func TestRegisterEnricher(t *testing.T) {
	tests := []struct {
		name       string
		framework  string
		enricher   enrichment.Enricher
		shouldReg  bool
	}{
		{
			name:      "register_new_framework",
			framework: "custom",
			enricher:  &mockEnricher{fw: "custom"},
			shouldReg: true,
		},
		{
			name:      "empty_framework_skipped",
			framework: "",
			enricher:  &mockEnricher{fw: "empty"},
			shouldReg: false,
		},
		{
			name:      "nil_enricher_skipped",
			framework: "nilfw",
			enricher:  nil,
			shouldReg: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enrichment.RegisterEnricher(tt.framework, tt.enricher)

			c := &contracts2.Contract{
				ID:   "test/custom/1",
				Type: contracts2.ContractHTTP,
				Meta: map[string]any{"framework": tt.framework},
			}
			enrichment.EnrichHTTPContract(c, []byte("package x"), "go")

			_, hasHints := c.Meta["schema_hints"]
			if tt.shouldReg && !hasHints {
				t.Fatal("expected schema_hints after registering, got none")
			}
			if !tt.shouldReg && hasHints {
				t.Fatal("expected no schema_hints for empty/nil registration, got present")
			}
		})
	}
}

type mockEnricher struct {
	fw string
}

func (m *mockEnricher) Enrich(c *contracts2.Contract, src []byte, handlerNode *basetypes.Node) []enrichment.SchemaHint {
	hints := []enrichment.SchemaHint{
		{FieldName: "mock_field", Type: "mock_type", Source: "response_json"},
	}
	return hints
}

func (m *mockEnricher) SupportedFrameworks() []string {
	return []string{m.fw}
}
