package contracts2

import (
	"testing"
)

// --- TestRegistry_AddAll ---

// TestRegistry_AddAll 验证批量插入并设置 RepoPrefix。
func TestRegistry_AddAll(t *testing.T) {
	reg := NewRegistry()

	contracts := []Contract{
		{ID: "http-a", Type: ContractHTTP, Role: RoleProvider},
		{ID: "http-b", Type: ContractHTTP, Role: RoleConsumer},
		{ID: "grpc-a", Type: ContractGRPC, Role: RoleProvider},
	}
	reg.AddAll(contracts, "myrepo")

	if reg.Count() != 3 {
		t.Fatalf("Count() = %d, want 3", reg.Count())
	}

	// Verify RepoPrefix was set
	c, ok := reg.ByID("http-a")
	if !ok {
		t.Fatal("ByID(http-a) not found")
	}
	if c.RepoPrefix != "myrepo" {
		t.Errorf("RepoPrefix = %q, want %q", c.RepoPrefix, "myrepo")
	}

	// Verify byRepo works
	byRepo := reg.ByRepo("myrepo")
	if len(byRepo) != 3 {
		t.Fatalf("ByRepo(myrepo) = %d contracts, want 3", len(byRepo))
	}
}

// --- TestRegistry_AddAllScoped ---

// TestRegistry_AddAllScoped 验证批量插入并设置 RepoPrefix + WorkspaceID。
func TestRegistry_AddAllScoped(t *testing.T) {
	reg := NewRegistry()

	contracts := []Contract{
		{ID: "http-a", Type: ContractHTTP, Role: RoleProvider},
		{ID: "http-b", Type: ContractHTTP, Role: RoleConsumer},
	}
	reg.AddAllScoped(contracts, "myrepo", "workspace-1")

	if reg.Count() != 2 {
		t.Fatalf("Count() = %d, want 2", reg.Count())
	}

	c, ok := reg.ByID("http-a")
	if !ok {
		t.Fatal("ByID(http-a) not found")
	}
	if c.RepoPrefix != "myrepo" {
		t.Errorf("RepoPrefix = %q, want %q", c.RepoPrefix, "myrepo")
	}
	if c.WorkspaceID != "workspace-1" {
		t.Errorf("WorkspaceID = %q, want %q", c.WorkspaceID, "workspace-1")
	}

	wsList := reg.AllWorkspaces()
	if len(wsList) != 1 || wsList[0] != "workspace-1" {
		t.Errorf("AllWorkspaces() = %v, want [workspace-1]", wsList)
	}
}

// --- TestRegistry_ByRepo_BySymbol_ByFile_ByWorkspace ---

// TestRegistry_ByRepo_BySymbol_ByFile_ByWorkspace 验证多维索引查询。
func TestRegistry_ByRepo_BySymbol_ByFile_ByWorkspace(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "c1", Type: ContractHTTP, Role: RoleProvider,
		RepoPrefix: "repo-a", SymbolID: "sym-1",
		FilePath: "src/a.go", WorkspaceID: "ws-1",
	})
	reg.Add(Contract{
		ID: "c2", Type: ContractHTTP, Role: RoleConsumer,
		RepoPrefix: "repo-a", SymbolID: "sym-2",
		FilePath: "src/b.go", WorkspaceID: "ws-1",
	})
	reg.Add(Contract{
		ID: "c3", Type: ContractGRPC, Role: RoleProvider,
		RepoPrefix: "repo-b", SymbolID: "sym-1",
		FilePath: "src/c.proto", WorkspaceID: "ws-2",
	})

	t.Run("ByRepo", func(t *testing.T) {
		r := reg.ByRepo("repo-a")
		if len(r) != 2 {
			t.Fatalf("ByRepo(repo-a) = %d, want 2", len(r))
		}
		r2 := reg.ByRepo("repo-b")
		if len(r2) != 1 {
			t.Fatalf("ByRepo(repo-b) = %d, want 1", len(r2))
		}
		r3 := reg.ByRepo("nonexistent")
		if len(r3) != 0 {
			t.Fatalf("ByRepo(nonexistent) = %d, want 0", len(r3))
		}
	})

	t.Run("BySymbol", func(t *testing.T) {
		s := reg.BySymbol("sym-1")
		if len(s) != 2 {
			t.Fatalf("BySymbol(sym-1) = %d, want 2", len(s))
		}
		s2 := reg.BySymbol("sym-2")
		if len(s2) != 1 {
			t.Fatalf("BySymbol(sym-2) = %d, want 1", len(s2))
		}
	})

	t.Run("ByFile", func(t *testing.T) {
		f := reg.ByFile("src/a.go")
		if len(f) != 1 || f[0].ID != "c1" {
			t.Fatalf("ByFile(src/a.go) = %d, want 1 (c1)", len(f))
		}
		f2 := reg.ByFile("src/b.go")
		if len(f2) != 1 || f2[0].ID != "c2" {
			t.Fatalf("ByFile(src/b.go) = %d, want 1 (c2)", len(f2))
		}
	})

	t.Run("ByWorkspace", func(t *testing.T) {
		w := reg.ByWorkspace("ws-1")
		if len(w) != 2 {
			t.Fatalf("ByWorkspace(ws-1) = %d, want 2", len(w))
		}
		w2 := reg.ByWorkspace("ws-2")
		if len(w2) != 1 {
			t.Fatalf("ByWorkspace(ws-2) = %d, want 1", len(w2))
		}
	})
}

// --- TestRegistry_EvictRepo ---

// TestRegistry_EvictRepo 验证驱逐仓库所有契约。
func TestRegistry_EvictRepo(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "c1", Type: ContractHTTP, Role: RoleProvider,
		RepoPrefix: "repo-a", WorkspaceID: "ws-1", SymbolID: "sym-1", FilePath: "f1.go",
	})
	reg.Add(Contract{
		ID: "c2", Type: ContractHTTP, Role: RoleConsumer,
		RepoPrefix: "repo-a", WorkspaceID: "ws-1",
	})
	reg.Add(Contract{
		ID: "c3", Type: ContractGRPC, Role: RoleProvider,
		RepoPrefix: "repo-b", WorkspaceID: "ws-2",
	})

	n := reg.EvictRepo("repo-a")
	if n != 2 {
		t.Fatalf("EvictRepo(repo-a) = %d, want 2", n)
	}
	if reg.Count() != 1 {
		t.Fatalf("Count() after evict = %d, want 1", reg.Count())
	}
	if _, ok := reg.ByID("c1"); ok {
		t.Error("ByID(c1) should not exist after evict")
	}
	if _, ok := reg.ByID("c2"); ok {
		t.Error("ByID(c2) should not exist after evict")
	}
	if _, ok := reg.ByID("c3"); !ok {
		t.Error("ByID(c3) should still exist")
	}
	if len(reg.ByRepo("repo-a")) != 0 {
		t.Error("ByRepo(repo-a) should be empty after evict")
	}
	// 验证 slice 索引也被清理
	if len(reg.BySymbol("sym-1")) != 0 {
		t.Error("BySymbol(sym-1) should be empty after evict")
	}
	if len(reg.ByFile("f1.go")) != 0 {
		t.Error("ByFile(f1.go) should be empty after evict")
	}
	if len(reg.ByWorkspace("ws-1")) != 0 {
		t.Error("ByWorkspace(ws-1) should be empty after evict")
	}

	// Evicting nonexistent repo returns 0
	n2 := reg.EvictRepo("nonexistent")
	if n2 != 0 {
		t.Errorf("EvictRepo(nonexistent) = %d, want 0", n2)
	}
}

// --- TestRegistry_ReplaceByID ---

// TestRegistry_ReplaceByID 验证替换指定 ID 的契约。
func TestRegistry_ReplaceByID(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{
		ID: "c1", Type: ContractHTTP, Role: RoleProvider,
		RepoPrefix: "repo-a", WorkspaceID: "ws-1", SymbolID: "sym-1",
	})

	// Replace with new contracts sharing same ID
	reg.ReplaceByID("c1", []Contract{
		{Type: ContractGRPC, Role: RoleProvider, RepoPrefix: "repo-b", WorkspaceID: "ws-2", SymbolID: "sym-2"},
	})

	c, ok := reg.ByID("c1")
	if !ok {
		t.Fatal("ByID(c1) should exist after replace")
	}
	if c.Type != ContractGRPC {
		t.Errorf("Type = %s, want grpc", c.Type)
	}
	if c.RepoPrefix != "repo-b" {
		t.Errorf("RepoPrefix = %q, want repo-b", c.RepoPrefix)
	}
	if c.WorkspaceID != "ws-2" {
		t.Errorf("WorkspaceID = %q, want ws-2", c.WorkspaceID)
	}
	// Old indexes should not contain the old entry
	if len(reg.ByRepo("repo-a")) != 0 {
		t.Error("ByRepo(repo-a) should be empty after replace")
	}
	if len(reg.BySymbol("sym-1")) != 0 {
		t.Error("BySymbol(sym-1) should be empty after replace")
	}
	// New indexes should contain the new entry
	if len(reg.ByRepo("repo-b")) != 1 {
		t.Error("ByRepo(repo-b) should have 1 contract after replace")
	}
	if len(reg.BySymbol("sym-2")) != 1 {
		t.Error("BySymbol(sym-2) should have 1 contract after replace")
	}

	// Replace nonexistent ID still works
	reg.ReplaceByID("nonexistent", []Contract{
		{Type: ContractHTTP, Role: RoleConsumer},
	})
	nc, ok := reg.ByID("nonexistent")
	if !ok {
		t.Fatal("ByID(nonexistent) should exist after replace")
	}
	if nc.Type != ContractHTTP {
		t.Errorf("Type = %s, want http", nc.Type)
	}
}

// --- TestRegistry_AllWorkspaces_AllIDs ---

// TestRegistry_AllWorkspaces_AllIDs 验证工作空间和 ID 列表查询。
func TestRegistry_AllWorkspaces_AllIDs(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{ID: "c1", WorkspaceID: "ws-1", Type: ContractHTTP, Role: RoleProvider})
	reg.Add(Contract{ID: "c2", WorkspaceID: "ws-1", Type: ContractHTTP, Role: RoleConsumer})
	reg.Add(Contract{ID: "c3", WorkspaceID: "ws-2", Type: ContractGRPC, Role: RoleProvider})

	t.Run("AllWorkspaces", func(t *testing.T) {
		wsList := reg.AllWorkspaces()
		if len(wsList) != 2 {
			t.Fatalf("AllWorkspaces() len = %d, want 2", len(wsList))
		}
		seen := map[string]bool{}
		for _, ws := range wsList {
			seen[ws] = true
		}
		if !seen["ws-1"] || !seen["ws-2"] {
			t.Errorf("AllWorkspaces() = %v, missing expected workspaces", wsList)
		}
	})

	t.Run("AllIDs", func(t *testing.T) {
		ids := reg.AllIDs()
		if len(ids) != 3 {
			t.Fatalf("AllIDs() len = %d, want 3", len(ids))
		}
		seen := map[string]bool{}
		for _, id := range ids {
			seen[id] = true
		}
		for _, want := range []string{"c1", "c2", "c3"} {
			if !seen[want] {
				t.Errorf("AllIDs() missing %q", want)
			}
		}
	})
}

// --- TestRegistry_Clear ---

// TestRegistry_Clear 验证清空注册表。
func TestRegistry_Clear(t *testing.T) {
	reg := NewRegistry()

	reg.AddAll([]Contract{
		{ID: "c1", Type: ContractHTTP, Role: RoleProvider, RepoPrefix: "repo-a"},
		{ID: "c2", Type: ContractHTTP, Role: RoleConsumer, RepoPrefix: "repo-a"},
	}, "repo-a")

	reg.Clear()

	if reg.Count() != 0 {
		t.Errorf("Count() after Clear = %d, want 0", reg.Count())
	}
	if len(reg.ByRepo("repo-a")) != 0 {
		t.Error("ByRepo(repo-a) should be empty after Clear")
	}
	if len(reg.AllIDs()) != 0 {
		t.Error("AllIDs() should be empty after Clear")
	}
	if len(reg.AllWorkspaces()) != 0 {
		t.Error("AllWorkspaces() should be empty after Clear")
	}
}

// --- TestRegistry_CopySemantics ---

// TestRegistry_CopySemantics 验证查询返回的是副本，修改不影响注册表。
func TestRegistry_CopySemantics(t *testing.T) {
	reg := NewRegistry()

	reg.Add(Contract{ID: "c1", RepoPrefix: "repo-a", Type: ContractHTTP, Role: RoleProvider})

	byRepo := reg.ByRepo("repo-a")
	if len(byRepo) != 1 {
		t.Fatalf("ByRepo(repo-a) = %d, want 1", len(byRepo))
	}
	// Mutate the returned slice
	byRepo[0].ID = "modified"

	// Re-query should return original
	byRepo2 := reg.ByRepo("repo-a")
	if byRepo2[0].ID != "c1" {
		t.Errorf("ByRepo returned mutated data: ID = %q, want c1", byRepo2[0].ID)
	}
}
