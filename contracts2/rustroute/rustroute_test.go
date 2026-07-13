package rustroute_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/rustroute"
	"github.com/winezer0/parser/basetypes"
)

func TestRustExtractor_AxumSimple(t *testing.T) {
	src := []byte(`use axum::Router;

fn app() -> Router {
    Router::new()
        .route("/users", get(list_users).post(create_user))
        .route("/health", get(hello_handler))
}
`)
	ext := &rustroute.RustExtractor{}
	got := ext.Extract("routes.rs", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}

	paths := map[string]string{}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			paths[p] = c.Meta["method"].(string)
		}
	}

	// /users has get().post() → first method is GET
	if m, ok := paths["/users"]; !ok {
		t.Errorf("expected path /users not found")
	} else if m != "GET" {
		t.Errorf("expected method GET for /users, got %s", m)
	}

	// /health has get() → GET
	if m, ok := paths["/health"]; !ok {
		t.Errorf("expected path /health not found")
	} else if m != "GET" {
		t.Errorf("expected method GET for /health, got %s", m)
	}

	// Check framework and language
	for _, c := range got {
		if fw, ok := c.Meta["framework"].(string); !ok || fw != "axum" {
			t.Errorf("framework = %v, want axum", c.Meta["framework"])
		}
		if lang, ok := c.Meta["language"].(string); !ok || lang != "rust" {
			t.Errorf("language = %v, want rust", c.Meta["language"])
		}
		if c.Confidence != 0.85 {
			t.Errorf("confidence = %v, want 0.85", c.Confidence)
		}
		if c.Role != contracts2.RoleProvider {
			t.Errorf("role = %v, want provider", c.Role)
		}
		if c.Type != contracts2.ContractHTTP {
			t.Errorf("type = %v, want http", c.Type)
		}
	}
}

func TestRustExtractor_AxumMultiMethod(t *testing.T) {
	src := []byte(`use axum::Router;

fn app() -> Router {
    Router::new()
        .route("/users/{id}", get(get_user).put(update_user).delete(delete_user))
        .route("/posts", post(create_post))
}
`)
	ext := &rustroute.RustExtractor{}
	got := ext.Extract("routes.rs", src, nil, nil)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	paths := map[string]string{}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			paths[p] = c.Meta["method"].(string)
		}
	}

	// /users/{id} has get().put().delete() → first method is GET
	if m, ok := paths["/users/{id}"]; !ok {
		t.Errorf("expected path /users/{id} not found")
	} else if m != "GET" {
		t.Errorf("expected method GET for /users/{id}, got %s", m)
	}

	// /posts has post() → POST
	if m, ok := paths["/posts"]; !ok {
		t.Errorf("expected path /posts not found")
	} else if m != "POST" {
		t.Errorf("expected method POST for /posts, got %s", m)
	}
}

func TestRustExtractor_ActixResource(t *testing.T) {
	src := []byte(`use actix_web::{web, App};

fn config(cfg: &mut web::ServiceConfig) {
    cfg
        .service(web::resource("/users").route(web::get().to(list_users)))
        .service(web::resource("/posts").route(web::post().to(create_post)));
}
`)
	ext := &rustroute.RustExtractor{}
	got := ext.Extract("routes.rs", src, nil, nil)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	paths := map[string]string{}
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			paths[p] = c.Meta["method"].(string)
		}
	}

	// /users has web::get() → GET
	if m, ok := paths["/users"]; !ok {
		t.Errorf("expected path /users not found")
	} else if m != "GET" {
		t.Errorf("expected method GET for /users, got %s", m)
	}

	// /posts has web::post() → POST
	if m, ok := paths["/posts"]; !ok {
		t.Errorf("expected path /posts not found")
	} else if m != "POST" {
		t.Errorf("expected method POST for /posts, got %s", m)
	}

	// Check framework
	for _, c := range got {
		if fw, ok := c.Meta["framework"].(string); !ok || fw != "actix" {
			t.Errorf("framework = %v, want actix", c.Meta["framework"])
		}
	}
}

func TestRustExtractor_ActixScope(t *testing.T) {
	src := []byte(`use actix_web::{web, App};

fn config(cfg: &mut web::ServiceConfig) {
    cfg.service(
        web::scope("/api")
            .service(web::resource("/users").route(web::get().to(list_users)))
            .service(web::resource("/posts").route(web::post().to(create_post)))
    );
}
`)
	ext := &rustroute.RustExtractor{}
	got := ext.Extract("routes.rs", src, nil, nil)

	// Should have: 1 scope + 2 resources
	if len(got) != 3 {
		t.Fatalf("expected 3 contracts (1 scope + 2 resources), got %d; details: %+v", len(got), got)
	}

	// Check scope
	foundScope := false
	foundUsers := false
	foundPosts := false
	for _, c := range got {
		if p, ok := c.Meta["path"].(string); ok {
			m := c.Meta["method"].(string)
			if p == "/api" && m == "SCOPE" {
				foundScope = true
			}
			if p == "/api/users" && m == "GET" {
				foundUsers = true
			}
			if p == "/api/posts" && m == "POST" {
				foundPosts = true
			}
		}
	}

	if !foundScope {
		t.Errorf("expected scope /api not found")
	}
	if !foundUsers {
		t.Errorf("expected resource /api/users not found")
	}
	if !foundPosts {
		t.Errorf("expected resource /api/posts not found")
	}
}

func TestRustExtractor_NoMatch(t *testing.T) {
	src := []byte(`fn main() {
    println!("Hello, world!");
    let x = 42;
}
`)
	ext := &rustroute.RustExtractor{}
	got := ext.Extract("main.rs", src, nil, nil)

	if len(got) != 0 {
		t.Fatalf("expected 0 contracts for non-route file, got %d", len(got))
	}
}

func TestRustExtractor_SupportedLanguages(t *testing.T) {
	ext := &rustroute.RustExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "rust" {
		t.Fatalf("expected [rust], got %v", langs)
	}
}

func TestRustExtractor_WithNodes(t *testing.T) {
	src := []byte(`use axum::Router;

fn app() -> Router {
    Router::new()
        .route("/users", get(list_users))
}
`)
	ext := &rustroute.RustExtractor{}
	nodes := []*basetypes.Node{
		{
			ID:        "func_list_users",
			Name:      "list_users",
			FilePath:  "routes.rs",
			StartLine: 1,
			EndLine:   5,
		},
	}
	got := ext.Extract("routes.rs", src, nodes, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if c.FilePath != "routes.rs" {
		t.Errorf("file_path = %q, want routes.rs", c.FilePath)
	}
	if c.ID == "" {
		t.Error("contract ID should not be empty")
	}
}
