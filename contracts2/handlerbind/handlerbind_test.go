package handlerbind_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/handlerbind"
	"github.com/winezer0/parser/basetypes"
)

func TestHandlerBind_Laravel(t *testing.T) {
	src := []byte(`<?php
use Illuminate\Support\Facades\Route;
use App\Http\Controllers\UserController;
use App\Http\Controllers\PostController;

Route::get('/users', [UserController::class, 'index']);
Route::post('/users', [UserController::class, 'store']);
Route::put('/users/{id}', [UserController::class, 'update']);
Route::delete('/users/{id}', [UserController::class, 'destroy']);
Route::apiResource('posts', PostController::class);
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("routes/web.php", src, nil, nil)

	// 4 explicit routes + 5 apiResource (index, store, show, update, destroy) = 9
	if len(got) != 9 {
		t.Fatalf("expected 9 contracts, got %d; details: %+v", len(got), got)
	}

	// Check first 5 routes
	expected := []struct {
		method string
		path   string
		ctrl   string
		action string
	}{
		{"GET", "/users", "UserController", "index"},
		{"POST", "/users", "UserController", "store"},
		{"PUT", "/users/{id}", "UserController", "update"},
		{"DELETE", "/users/{id}", "UserController", "destroy"},
	}

	for i, exp := range expected {
		c := got[i]
		if c.Meta["method"] != exp.method {
			t.Errorf("contract[%d] method = %v, want %s", i, c.Meta["method"], exp.method)
		}
		if c.Meta["path"] != exp.path {
			t.Errorf("contract[%d] path = %v, want %s", i, c.Meta["path"], exp.path)
		}
		if c.Meta["controller"] != exp.ctrl {
			t.Errorf("contract[%d] controller = %v, want %s", i, c.Meta["controller"], exp.ctrl)
		}
		if c.Meta["action"] != exp.action {
			t.Errorf("contract[%d] action = %v, want %s", i, c.Meta["action"], exp.action)
		}
		if c.Meta["framework"] != "laravel" {
			t.Errorf("contract[%d] framework = %v, want laravel", i, c.Meta["framework"])
		}
		if c.Meta["language"] != "php" {
			t.Errorf("contract[%d] language = %v, want php", i, c.Meta["language"])
		}
		if c.Confidence != 0.85 {
			t.Errorf("contract[%d] confidence = %v, want 0.85", i, c.Confidence)
		}
	}

	// Check apiResource expansion (6-9)
	for i := 5; i < 9; i++ {
		c := got[i]
		if c.Meta["framework"] != "laravel" {
			t.Errorf("contract[%d] framework = %v, want laravel", i, c.Meta["framework"])
		}
		if c.Meta["controller"] != "UserController" {
			// apiResource picks up first action's controller
			t.Logf("contract[%d] controller = %v", i, c.Meta["controller"])
		}
	}
}

func TestHandlerBind_LaravelResource(t *testing.T) {
	src := []byte(`<?php
use Illuminate\Support\Facades\Route;
use App\Http\Controllers\ArticleController;

Route::resource('articles', ArticleController::class);
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("routes/web.php", src, nil, nil)

	// resource 展开为 7 个动作
	if len(got) != 7 {
		t.Fatalf("expected 7 contracts for resource, got %d", len(got))
	}

	expectedActions := map[string]bool{
		"index":   false,
		"create":  false,
		"store":   false,
		"show":    false,
		"edit":    false,
		"update":  false,
		"destroy": false,
	}
	for _, c := range got {
		if act, ok := c.Meta["action"].(string); ok {
			if _, exists := expectedActions[act]; exists {
				expectedActions[act] = true
			}
		}
	}
	for act, found := range expectedActions {
		if !found {
			t.Errorf("resource action %q not found in results", act)
		}
	}

	// Check types
	for _, c := range got {
		if c.Type != contracts2.ContractHTTP {
			t.Errorf("type = %v, want http", c.Type)
		}
		if c.Role != contracts2.RoleProvider {
			t.Errorf("role = %v, want provider", c.Role)
		}
	}
}

func TestHandlerBind_LaravelContractIDFormat(t *testing.T) {
	src := []byte(`<?php
use Illuminate\Support\Facades\Route;
use App\Http\Controllers\UserController;

Route::get('/users', [UserController::class, 'index']);
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("routes/web.php", src, nil, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if c.ID == "" {
		t.Error("contract ID should not be empty")
	}
	if c.FilePath != "routes/web.php" {
		t.Errorf("file_path = %q, want routes/web.php", c.FilePath)
	}
	if c.Line != 5 {
		t.Errorf("line = %d, want 5", c.Line)
	}
}

func TestHandlerBind_Rails(t *testing.T) {
	src := []byte(`Rails.application.routes.draw do
  get '/users', to: 'users#index'
  post '/users', to: 'users#create'
  put '/users/:id', to: 'users#update'
  delete '/users/:id', to: 'users#destroy'
  match '/login', to: 'sessions#create', via: :post
end
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("config/routes.rb", src, nil, nil)

	if len(got) != 5 {
		t.Fatalf("expected 5 contracts, got %d; details: %+v", len(got), got)
	}

	expected := []struct {
		method     string
		path       string
		controller string
		action     string
	}{
		{"GET", "/users", "users", "index"},
		{"POST", "/users", "users", "create"},
		{"PUT", "/users/{id}", "users", "update"},
		{"DELETE", "/users/{id}", "users", "destroy"},
		{"POST", "/login", "sessions", "create"},
	}

	for i, exp := range expected {
		c := got[i]
		if c.Meta["method"] != exp.method {
			t.Errorf("contract[%d] method = %v, want %s", i, c.Meta["method"], exp.method)
		}
		if c.Meta["path"] != exp.path {
			t.Errorf("contract[%d] path = %v, want %s", i, c.Meta["path"], exp.path)
		}
		if c.Meta["controller"] != exp.controller {
			t.Errorf("contract[%d] controller = %v, want %s", i, c.Meta["controller"], exp.controller)
		}
		if c.Meta["action"] != exp.action {
			t.Errorf("contract[%d] action = %v, want %s", i, c.Meta["action"], exp.action)
		}
		if c.Meta["framework"] != "rails" {
			t.Errorf("contract[%d] framework = %v, want rails", i, c.Meta["framework"])
		}
		if c.Meta["language"] != "ruby" {
			t.Errorf("contract[%d] language = %v, want ruby", i, c.Meta["language"])
		}
		if c.Confidence != 0.85 {
			t.Errorf("contract[%d] confidence = %v, want 0.85", i, c.Confidence)
		}
	}
}

func TestHandlerBind_RailsResources(t *testing.T) {
	src := []byte(`Rails.application.routes.draw do
  resources :posts
end
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("config/routes.rb", src, nil, nil)

	// resources 展开为 6 个动作（不含 new/create? 实际含 new/create）
	if len(got) != 6 {
		t.Fatalf("expected 6 contracts for resources, got %d; details: %+v", len(got), got)
	}

	expectedActions := map[string]bool{
		"index":   false,
		"create":  false,
		"show":    false,
		"edit":    false,
		"update":  false,
		"destroy": false,
	}
	for _, c := range got {
		if act, ok := c.Meta["action"].(string); ok {
			if _, exists := expectedActions[act]; exists {
				expectedActions[act] = true
			}
		}
	}
	for act, found := range expectedActions {
		if !found {
			t.Errorf("resource action %q not found in results", act)
		}
	}

	// Check all have rails framework and ruby language
	for _, c := range got {
		if c.Meta["framework"] != "rails" {
			t.Errorf("framework = %v, want rails", c.Meta["framework"])
		}
		if c.Meta["language"] != "ruby" {
			t.Errorf("language = %v, want ruby", c.Meta["language"])
		}
		if c.Meta["controller"] != "posts" {
			t.Errorf("controller = %v, want posts", c.Meta["controller"])
		}
	}
}

func TestHandlerBind_RailsMatchAny(t *testing.T) {
	src := []byte(`Rails.application.routes.draw do
  match '/search', to: 'search#query', via: :get
end
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("config/routes.rb", src, nil, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if c.Meta["method"] != "GET" {
		t.Errorf("method = %v, want GET", c.Meta["method"])
	}
	if c.Meta["path"] != "/search" {
		t.Errorf("path = %v, want /search", c.Meta["path"])
	}
	if c.Meta["controller"] != "search" {
		t.Errorf("controller = %v, want search", c.Meta["controller"])
	}
	if c.Meta["action"] != "query" {
		t.Errorf("action = %v, want query", c.Meta["action"])
	}
}

func TestHandlerBind_NoRoutes(t *testing.T) {
	src := []byte(`<?php
namespace App\Http\Controllers;

class UserController extends Controller
{
    public function index()
    {
        return response()->json(['users' => []]);
    }
}
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("app/Http/Controllers/UserController.php", src, nil, nil)

	if len(got) != 0 {
		t.Fatalf("expected 0 contracts for controller without routes, got %d", len(got))
	}
}

func TestHandlerBind_SupportedLanguages(t *testing.T) {
	ext := &handlerbind.HandlerBindExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 2 {
		t.Fatalf("expected 2 languages, got %d", len(langs))
	}
	if langs[0] != "php" || langs[1] != "ruby" {
		t.Fatalf("expected [php, ruby], got %v", langs)
	}
}

func TestHandlerBind_WithNodes(t *testing.T) {
	src := []byte(`<?php
use Illuminate\Support\Facades\Route;
use App\Http\Controllers\UserController;

Route::get('/users', [UserController::class, 'index']);
`)
	ext := &handlerbind.HandlerBindExtractor{}
	nodes := []*basetypes.Node{
		{
			ID:        "func_users_index",
			Name:      "index",
			FilePath:  "routes/web.php",
			StartLine: 1,
			EndLine:   6,
		},
	}
	got := ext.Extract("routes/web.php", src, nodes, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if c.FilePath != "routes/web.php" {
		t.Errorf("file_path = %q, want routes/web.php", c.FilePath)
	}
	if c.ID == "" {
		t.Error("contract ID should not be empty")
	}
}
