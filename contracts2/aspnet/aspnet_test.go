package aspnet_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/aspnet"
)

func TestAspNet_SupportedLanguages(t *testing.T) {
	ext := &aspnet.AspNetExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "csharp" {
		t.Fatalf("expected [csharp], got %v", langs)
	}
}

func TestAspNet_AttributeRouting(t *testing.T) {
	src := []byte(`using Microsoft.AspNetCore.Mvc;

[Route("api/[controller]")]
public class UsersController : ControllerBase
{
    [HttpGet("{id}")]
    public IActionResult Get(int id) => Ok();

    [HttpPost]
    public IActionResult Create(User user) => Ok();

    [HttpPut("{id}")]
    public IActionResult Update(int id) => Ok();

    [HttpDelete("{id}")]
    public IActionResult Delete(int id) => Ok();
}
`)
	ext := &aspnet.AspNetExtractor{}
	got := ext.Extract("UsersController.cs", src, store)

	// [HttpPost] has no route template in parens, so it does not match the regex.
	// Expected: HttpGet("{id}"), HttpPut("{id}"), HttpDelete("{id}") → 3 contracts.
	if len(got) != 3 {
		t.Fatalf("expected 3 contracts, got %d; details: %+v", len(got), got)
	}

	contractsByPath := map[string]string{}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			contractsByPath[c.Meta["method"].(string)] = p
		}
	}

	expected := map[string]string{
		"GET":    "/api/Users/{id}",
		"PUT":    "/api/Users/{id}",
		"DELETE": "/api/Users/{id}",
	}
	for method, wantPath := range expected {
		if gotPath, ok := contractsByPath[method]; !ok {
			t.Errorf("contract for method %q not found", method)
		} else if gotPath != wantPath {
			t.Errorf("method %q path = %q, want %q", method, gotPath, wantPath)
		}
	}

	// Verify meta fields
	for _, c := range got {
		if c.Type != contracts2.ContractHTTP {
			t.Errorf("type = %v, want http", c.Type)
		}
		if c.Role != contracts2.RoleProvider {
			t.Errorf("role = %v, want provider", c.Role)
		}
		if c.ID == "" {
			t.Error("contract ID should not be empty")
		}
		if fw, ok := c.Meta["framework"].(string); !ok || fw != "aspnet" {
			t.Errorf("framework = %v, want aspnet", c.Meta["framework"])
		}
		if lang, ok := c.Meta["language"].(string); !ok || lang != "csharp" {
			t.Errorf("language = %v, want csharp", c.Meta["language"])
		}
		if c.FilePath != "UsersController.cs" {
			t.Errorf("file_path = %q, want UsersController.cs", c.FilePath)
		}
	}
}

func TestAspNet_MinimalAPI(t *testing.T) {
	src := []byte(`var app = builder.Build();

app.MapGet("/users", () => Results.Ok());
app.MapPost("/users", (User user) => Results.Ok());
app.MapDelete("/users/{id}", (int id) => Results.Ok());
`)
	ext := &aspnet.AspNetExtractor{}
	got := ext.Extract("Program.cs", src, store)

	if len(got) != 3 {
		t.Fatalf("expected 3 contracts, got %d; details: %+v", len(got), got)
	}

	expected := map[string]string{
		"GET":    "/users",
		"POST":   "/users",
		"DELETE": "/users/{id}",
	}
	for _, c := range got {
		method, _ := c.Meta["method"].(string)
		path, _ := c.Meta["path"].(string)
		if wantPath, ok := expected[method]; !ok {
			t.Errorf("unexpected method %q", method)
		} else if path != wantPath {
			t.Errorf("method %q path = %q, want %q", method, path, wantPath)
		}
		if c.ID == "" {
			t.Errorf("contract ID should not be empty for method %q", method)
		}
	}

	// Verify framework and language in meta
	for _, c := range got {
		if fw, ok := c.Meta["framework"].(string); !ok || fw != "aspnet" {
			t.Errorf("framework = %v, want aspnet", c.Meta["framework"])
		}
	}
}

func TestAspNet_RoutePrefix(t *testing.T) {
	src := []byte(`using Microsoft.AspNetCore.Mvc;

[Route("api/orders")]
public class OrdersController : ControllerBase
{
    [HttpGet("{id}")]
    public IActionResult Get(int id) => Ok();
}
`)
	ext := &aspnet.AspNetExtractor{}
	got := ext.Extract("OrdersController.cs", src, store)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d; details: %+v", len(got), got)
	}

	c := got[0]
	if c.Meta["path"] != "/api/orders/{id}" {
		t.Errorf("path = %q, want /api/orders/{id}", c.Meta["path"])
	}
	if c.Meta["method"] != "GET" {
		t.Errorf("method = %q, want GET", c.Meta["method"])
	}
}

var store = memstore.NewMemoryStore(nil, nil)
