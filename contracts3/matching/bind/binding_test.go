package bind

import (
	"testing"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

func TestNameBasedResolver_Fixed(t *testing.T) {
	candidates := []NodeInfo{
		{ID: "sym_001", Name: "CreateUser", Kind: "function"},
		{ID: "sym_002", Name: "DeleteUser", Kind: "function"},
	}

	tests := []struct {
		name     string
		contract contracts3.Contract
		wantID   string
		wantConf float64
		wantOK   bool
	}{
		{
			name:     "exact match returns 0.9 confidence",
			contract: contracts3.Contract{SymbolID: "CreateUser"},
			wantID:   "sym_001",
			wantConf: 0.9,
			wantOK:   true,
		},
		{
			name:     "no match returns false",
			contract: contracts3.Contract{SymbolID: "UpdateUser"},
			wantID:   "",
			wantConf: 0,
			wantOK:   false,
		},
		{
			name:     "empty symbol returns false",
			contract: contracts3.Contract{SymbolID: ""},
			wantID:   "",
			wantConf: 0,
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NameBasedResolver{}
			gotID, gotConf, gotOK := r.Resolve(tt.contract, candidates)
			if gotID != tt.wantID || gotConf != tt.wantConf || gotOK != tt.wantOK {
				t.Errorf("Resolve() = (%q, %v, %v), want (%q, %v, %v)",
					gotID, gotConf, gotOK, tt.wantID, tt.wantConf, tt.wantOK)
			}
		})
	}
}

func TestResolveContract_Threshold(t *testing.T) {
	candidates := []NodeInfo{
		{ID: "sym_001", Name: "CreateUser", Kind: "function"},
	}

	tests := []struct {
		name     string
		contract contracts3.Contract
		wantOK   bool
	}{
		{
			name:     "0.9 passes 0.8 threshold",
			contract: contracts3.Contract{SymbolID: "CreateUser"},
			wantOK:   true,
		},
		{
			name:     "0.7 would fail 0.8 threshold",
			contract: contracts3.Contract{SymbolID: "NotFound"},
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolvers := []Resolver{NameBasedResolver{}}
			_, _, gotOK := ResolveContract(tt.contract, candidates, resolvers)
			if gotOK != tt.wantOK {
				t.Errorf("ResolveContract() ok = %v, want %v", gotOK, tt.wantOK)
			}
		})
	}
}

func TestGRPCResolver_ServerInterface(t *testing.T) {
	candidates := []NodeInfo{
		{ID: "srv_001", Name: "UserServiceServer", Kind: "interface"},
		{ID: "srv_002", Name: "OrderServiceServer", Kind: "interface"},
	}

	r := &GRPCResolver{}
	c := contracts3.Contract{
		Meta: map[string]any{basetypes.MetaService: "UserService", basetypes.MetaMethod: "GetUser"},
	}

	gotID, gotConf, gotOK := r.Resolve(c, candidates)
	if !gotOK {
		t.Fatalf("expected ok=true, got false")
	}
	if gotID != "srv_001" {
		t.Errorf("expected ID srv_001, got %q", gotID)
	}
	if gotConf != 0.8 {
		t.Errorf("expected confidence 0.8, got %v", gotConf)
	}
}

func TestGRPCResolver_RegisterCall(t *testing.T) {
	candidates := []NodeInfo{
		{ID: "reg_001", Name: "RegisterUserServiceServer", Kind: "call"},
		{ID: "srv_001", Name: "UserServiceServer", Kind: "interface"},
	}

	r := &GRPCResolver{}
	c := contracts3.Contract{
		Meta: map[string]any{basetypes.MetaService: "UserService", basetypes.MetaMethod: "GetUser"},
	}

	gotID, gotConf, gotOK := r.Resolve(c, candidates)
	if !gotOK {
		t.Fatalf("expected ok=true, got false")
	}
	if gotID != "reg_001" {
		t.Errorf("expected ID reg_001, got %q", gotID)
	}
	if gotConf != 0.95 {
		t.Errorf("expected confidence 0.95, got %v", gotConf)
	}
}

func TestOpenAPIResolver_OperationID(t *testing.T) {
	candidates := []NodeInfo{
		{ID: "fn_001", Name: "createUserHandler", Kind: "function"},
		{ID: "fn_002", Name: "deleteUserHandler", Kind: "function"},
	}

	r := &OpenAPIResolver{}
	c := contracts3.Contract{
		Meta: map[string]any{basetypes.MetaOperationID: "createUserHandler", basetypes.MetaPath: "/users", basetypes.MetaMethod: "POST"},
	}

	gotID, gotConf, gotOK := r.Resolve(c, candidates)
	if !gotOK {
		t.Fatalf("expected ok=true, got false")
	}
	if gotID != "fn_001" {
		t.Errorf("expected ID fn_001, got %q", gotID)
	}
	if gotConf != 0.95 {
		t.Errorf("expected confidence 0.95, got %v", gotConf)
	}
}
