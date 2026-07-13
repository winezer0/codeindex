package validation

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/shape"
)

// --- helpers ---

func makeRegistry(contracts []contracts2.Contract) *contracts2.Registry {
	reg := contracts2.NewRegistry()
	for _, c := range contracts {
		reg.Add(c)
	}
	return reg
}

func makeShape(name string, direction string, fields []shape.ShapeField) *shape.Shape {
	return &shape.Shape{
		Name:      name,
		Fields:    fields,
		JSONShape: map[string]any{"direction": direction},
	}
}

func makeLookup(shapes map[string]*shape.Shape) ShapeLookup {
	return func(symbolID string) *shape.Shape {
		return shapes[symbolID]
	}
}

func findIssue(issues []ContractIssue, kind string) *ContractIssue {
	for i := range issues {
		if issues[i].Kind == kind {
			return &issues[i]
		}
	}
	return nil
}

// --- orphan tests ---

func TestValidate_OrphanProvider(t *testing.T) {
	reg := makeRegistry([]contracts2.Contract{
		{
			ID:       "p1",
			Type:     contracts2.ContractHTTP,
			Role:     contracts2.RoleProvider,
			SymbolID: "sym_p",
		},
	})

	issues := Validate(reg, nil)
	issue := findIssue(issues, "orphan_provider")
	if issue == nil {
		t.Fatalf("expected orphan_provider issue, got: %v", issues)
	}
	if issue.Provider != "p1" {
		t.Errorf("expected provider p1, got %s", issue.Provider)
	}
	if issue.Severity != SeverityWarning {
		t.Errorf("expected warning severity, got %s", issue.Severity)
	}
}

func TestValidate_OrphanConsumer(t *testing.T) {
	reg := makeRegistry([]contracts2.Contract{
		{
			ID:       "c1",
			Type:     contracts2.ContractHTTP,
			Role:     contracts2.RoleConsumer,
			SymbolID: "sym_c",
		},
	})

	issues := Validate(reg, nil)
	issue := findIssue(issues, "orphan_consumer")
	if issue == nil {
		t.Fatalf("expected orphan_consumer issue, got: %v", issues)
	}
	if issue.Consumer != "c1" {
		t.Errorf("expected consumer c1, got %s", issue.Consumer)
	}
}

// --- field diff tests ---

func TestValidate_FieldAdded(t *testing.T) {
	providerShape := makeShape("Req", "request", []shape.ShapeField{
		{Name: "id", Type: "int"},
	})
	consumerShape := makeShape("Req", "request", []shape.ShapeField{
		{Name: "id", Type: "int"},
		{Name: "name", Type: "string"},
	})

	reg := makeRegistry([]contracts2.Contract{
		{ID: "p1", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider, SymbolID: "sym_p"},
		{ID: "c1", Type: contracts2.ContractHTTP, Role: contracts2.RoleConsumer, SymbolID: "sym_c"},
	})

	lookup := makeLookup(map[string]*shape.Shape{
		"sym_p": providerShape,
		"sym_c": consumerShape,
	})

	issues := Validate(reg, lookup)
	issue := findIssue(issues, "field_added")
	if issue == nil {
		t.Fatalf("expected field_added issue, got: %v", issues)
	}
	if issue.Severity != SeverityBreaking {
		t.Errorf("expected breaking for required request field added, got %s", issue.Severity)
	}
}

func TestValidate_FieldRemoved_Breaking(t *testing.T) {
	providerShape := makeShape("Resp", "response", []shape.ShapeField{
		{Name: "id", Type: "int"},
	})
	consumerShape := makeShape("Resp", "response", []shape.ShapeField{
		{Name: "id", Type: "int"},
		{Name: "total", Type: "float64"},
	})

	reg := makeRegistry([]contracts2.Contract{
		{ID: "p1", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider, SymbolID: "sym_p"},
		{ID: "c1", Type: contracts2.ContractHTTP, Role: contracts2.RoleConsumer, SymbolID: "sym_c"},
	})

	lookup := makeLookup(map[string]*shape.Shape{
		"sym_p": providerShape,
		"sym_c": consumerShape,
	})

	issues := Validate(reg, lookup)
	issue := findIssue(issues, "field_removed")
	if issue == nil {
		t.Fatalf("expected field_removed issue, got: %v", issues)
	}
	if issue.Severity != SeverityBreaking {
		t.Errorf("expected breaking for response field removed, got %s", issue.Severity)
	}
}

func TestValidate_TypeChanged_Breaking(t *testing.T) {
	providerShape := makeShape("Resp", "response", []shape.ShapeField{
		{Name: "count", Type: "string"},
	})
	consumerShape := makeShape("Resp", "response", []shape.ShapeField{
		{Name: "count", Type: "int"},
	})

	reg := makeRegistry([]contracts2.Contract{
		{ID: "p1", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider, SymbolID: "sym_p"},
		{ID: "c1", Type: contracts2.ContractHTTP, Role: contracts2.RoleConsumer, SymbolID: "sym_c"},
	})

	lookup := makeLookup(map[string]*shape.Shape{
		"sym_p": providerShape,
		"sym_c": consumerShape,
	})

	issues := Validate(reg, lookup)
	issue := findIssue(issues, "type_changed")
	if issue == nil {
		t.Fatalf("expected type_changed issue, got: %v", issues)
	}
	if issue.Severity != SeverityBreaking {
		t.Errorf("expected breaking for incompatible response type change, got %s", issue.Severity)
	}
}

func TestValidate_TypeChanged_NonBreaking(t *testing.T) {
	providerShape := makeShape("Resp", "response", []shape.ShapeField{
		{Name: "count", Type: "int"},
	})
	consumerShape := makeShape("Resp", "response", []shape.ShapeField{
		{Name: "count", Type: "int64"},
	})

	reg := makeRegistry([]contracts2.Contract{
		{ID: "p1", Type: contracts2.ContractHTTP, Role: contracts2.RoleProvider, SymbolID: "sym_p"},
		{ID: "c1", Type: contracts2.ContractHTTP, Role: contracts2.RoleConsumer, SymbolID: "sym_c"},
	})

	lookup := makeLookup(map[string]*shape.Shape{
		"sym_p": providerShape,
		"sym_c": consumerShape,
	})

	issues := Validate(reg, lookup)
	issue := findIssue(issues, "type_changed")
	if issue == nil {
		t.Fatalf("expected type_changed issue, got: %v", issues)
	}
	if issue.Severity != SeverityInfo {
		t.Errorf("expected info for compatible type change, got %s", issue.Severity)
	}
}

// --- primitiveCategory tests ---

func TestPrimitiveCategory(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"string", "string"},
		{"String", "string"},
		{"str", "string"},
		{"text", "string"},
		{"varchar", "string"},
		{"bool", "bool"},
		{"boolean", "bool"},
		{"Boolean", "bool"},
		{"int", "int"},
		{"int32", "int"},
		{"int64", "int"},
		{"uint8", "int"},
		{"float64", "float"},
		{"double", "float"},
		{"decimal", "float"},
		{"any", "any"},
		{"interface{}", "any"},
		{"object", "any"},
		{"time.Time", "time"},
		{"datetime", "time"},
		{"duration", "duration"},
		{"TimeSpan", "duration"},
		{"[]byte", "bytes"},
		{"binary", "bytes"},
		{"uuid", "uuid"},
		{"GUID", "uuid"},
		{"CustomStruct", ""},
		{"", ""},
		{"MyType", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := primitiveCategory(tt.input)
			if got != tt.expected {
				t.Errorf("primitiveCategory(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

// --- canAssign tests ---

func TestCanAssign(t *testing.T) {
	tests := []struct {
		to     string
		from   string
		expect bool
	}{
		// identical
		{"int", "int", true},
		{"string", "string", true},
		// same primitive category
		{"int", "int64", true},
		{"int32", "uint8", true},
		{"float64", "double", true},
		{"bool", "Boolean", true},
		{"string", "varchar", true},
		// any target
		{"any", "string", true},
		{"interface{}", "int", true},
		// any source
		{"string", "any", true},
		{"int", "any", true},
		// incompatible types
		{"string", "int", false},
		{"int", "string", false},
		{"float64", "string", false},
		{"bool", "int", false},
		// container stripping
		{"[]int", "int64", true},
		{"[]string", "text", true},
		{"Array<int>", "int32", true},
		{"List<string>", "varchar", true},
		// package prefix
		{"time.Time", "datetime", true},
		// nullable
		{"int", "?string", false},
		{"string", "?string", true},
		{"int", "?int", true},
	}

	for _, tt := range tests {
		name := tt.to + "_<-_" + tt.from
		t.Run(name, func(t *testing.T) {
			got := canAssign(tt.to, tt.from)
			if got != tt.expect {
				t.Errorf("canAssign(%q, %q) = %v, want %v", tt.to, tt.from, got, tt.expect)
			}
		})
	}
}
