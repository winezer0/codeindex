package contracts2_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/semantic/semtypes"
	"github.com/winezer0/parser/basetypes"
)

func TestLoadRegistryFromGraph_MemoryStore(t *testing.T) {
	nodes := []*basetypes.Node{
		{
			ID:         "contract::http/GET /api/users",
			Kind:       basetypes.KindContract,
			RepoPrefix: "repo1",
			FilePath:   "handlers/user.go",
			Meta: map[string]any{
				"type":   "http",
				"role":   "provider",
				"path":   "/api/users",
				"method": "GET",
			},
		},
		{
			ID:         "contract::http/POST /api/users",
			Kind:       basetypes.KindContract,
			RepoPrefix: "repo1",
			FilePath:   "handlers/user.go",
			Meta: map[string]any{
				"type":   "http",
				"role":   "provider",
				"path":   "/api/users",
				"method": "POST",
			},
		},
	}
	src := semtypes.NewMemoryStore(nodes, nil)
	reg := contracts2.LoadRegistryFromGraph(src, "repo1")
	if reg == nil {
		t.Fatal("expected registry, got nil")
	}
	if reg.Count() != 2 {
		t.Fatalf("expected 2 contracts, got %d", reg.Count())
	}
}

func TestLoadRegistryFromGraph_EmptyRepo(t *testing.T) {
	src := semtypes.NewMemoryStore(nil, nil)
	reg := contracts2.LoadRegistryFromGraph(src, "nonexistent")
	if reg != nil {
		t.Fatal("expected nil for empty repo")
	}
}

func TestLoadRegistryFromGraph_NilSource(t *testing.T) {
	reg := contracts2.LoadRegistryFromGraph(nil, "repo1")
	if reg != nil {
		t.Fatal("expected nil for nil source")
	}
}

func TestLoadRegistryFromGraph_SkipsNonContractNodes(t *testing.T) {
	nodes := []*basetypes.Node{
		{
			ID:         "func::handler.Users::main.go::10::5",
			Kind:       basetypes.KindFunction,
			RepoPrefix: "repo1",
			FilePath:   "handlers/user.go",
		},
		{
			ID:         "contract::http/GET /api/users",
			Kind:       basetypes.KindContract,
			RepoPrefix: "repo1",
			FilePath:   "handlers/user.go",
			Meta: map[string]any{
				"type": "http",
				"role": "provider",
			},
		},
	}
	src := semtypes.NewMemoryStore(nodes, nil)
	reg := contracts2.LoadRegistryFromGraph(src, "repo1")
	if reg == nil {
		t.Fatal("expected registry, got nil")
	}
	if reg.Count() != 1 {
		t.Fatalf("expected 1 contract (non-contract node filtered), got %d", reg.Count())
	}
}

func TestLoadRegistryFromGraph_SkipsEmptyID(t *testing.T) {
	nodes := []*basetypes.Node{
		{
			ID:         "",
			Kind:       basetypes.KindContract,
			RepoPrefix: "repo1",
			FilePath:   "handlers/user.go",
		},
	}
	src := semtypes.NewMemoryStore(nodes, nil)
	reg := contracts2.LoadRegistryFromGraph(src, "repo1")
	if reg != nil {
		t.Fatal("expected nil (empty ID skipped)")
	}
}

func TestLoadRegistryFromGraph_MultipleRepos(t *testing.T) {
	nodes := []*basetypes.Node{
		{
			ID:         "contract::http/GET /api/a",
			Kind:       basetypes.KindContract,
			RepoPrefix: "repo1",
			Meta:       map[string]any{"type": "http", "role": "provider"},
		},
		{
			ID:         "contract::http/GET /api/b",
			Kind:       basetypes.KindContract,
			RepoPrefix: "repo2",
			Meta:       map[string]any{"type": "http", "role": "provider"},
		},
	}
	src := semtypes.NewMemoryStore(nodes, nil)

	reg1 := contracts2.LoadRegistryFromGraph(src, "repo1")
	if reg1 == nil || reg1.Count() != 1 {
		t.Fatalf("expected 1 contract in repo1, got %v", reg1)
	}

	reg2 := contracts2.LoadRegistryFromGraph(src, "repo2")
	if reg2 == nil || reg2.Count() != 1 {
		t.Fatalf("expected 1 contract in repo2, got %v", reg2)
	}
}

func TestLoadRegistryFromGraph_MetaDecoding(t *testing.T) {
	nodes := []*basetypes.Node{
		{
			ID:         "contract::http/GET /api/users",
			Kind:       basetypes.KindContract,
			RepoPrefix: "repo1",
			FilePath:   "handlers/user.go",
			WorkspaceID: "ws1",
			ProjectID:   "proj1",
			Meta: map[string]any{
				"type":           "http",
				"role":           "consumer",
				"symbol_id":      "func::handler.Users::main.go::10::5",
				"line":           int64(42),
				"confidence":     0.85,
				"contract_meta":  map[string]any{"path": "/api/users", "method": "GET"},
			},
		},
	}
	src := semtypes.NewMemoryStore(nodes, nil)
	reg := contracts2.LoadRegistryFromGraph(src, "repo1")
	if reg == nil {
		t.Fatal("expected registry, got nil")
	}
	c, ok := reg.ByID("contract::http/GET /api/users")
	if !ok {
		t.Fatal("contract not found by ID")
	}
	if c.Type != "http" {
		t.Errorf("expected type http, got %s", c.Type)
	}
	if c.Role != "consumer" {
		t.Errorf("expected role consumer, got %s", c.Role)
	}
	if c.SymbolID != "func::handler.Users::main.go::10::5" {
		t.Errorf("unexpected symbol_id: %s", c.SymbolID)
	}
	if c.Line != 42 {
		t.Errorf("expected line 42, got %d", c.Line)
	}
	if c.WorkspaceID != "ws1" {
		t.Errorf("expected workspace ws1, got %s", c.WorkspaceID)
	}
	if c.ProjectID != "proj1" {
		t.Errorf("expected project proj1, got %s", c.ProjectID)
	}
	if c.Meta["path"] != "/api/users" {
		t.Errorf("expected meta path /api/users, got %v", c.Meta["path"])
	}
}
