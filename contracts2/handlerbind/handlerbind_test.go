package handlerbind_test

import (
	"testing"

	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/handlerbind"
)

func TestHandlerBind_Rails(t *testing.T) {
	src := []byte(`Rails.application.routes.draw do
  resources :users
  get 'login', to: 'sessions#create'
end
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("config/routes.rb", src, store)

	// resources :users → 6 actions + 1 explicit get → 7 contracts
	if len(got) < 6 {
		t.Fatalf("expected at least 6 contracts, got %d; details: %+v", len(got), got)
	}

	expected := []struct {
		method, path, controller, action string
	}{
		{"GET", "/users", "users", "index"},
		{"GET", "/users/new", "users", "create"},
		{"GET", "/users/{p1}", "users", "show"},
		{"GET", "/users/{p1}/edit", "users", "edit"},
		{"PUT", "/users/{p1}", "users", "update"},
		{"DELETE", "/users/{p1}", "users", "destroy"},
		{"GET", "/login", "sessions", "create"},
	}

	for i, exp := range expected {
		if i >= len(got) {
			t.Errorf("missing contract[%d]", i)
			continue
		}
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
	}

	for _, c := range got {
		if c.Meta["framework"] != "rails" {
			t.Errorf("framework = %v, want rails", c.Meta["framework"])
		}
	}
}

func TestHandlerBind_RailsResources(t *testing.T) {
	src := []byte(`Rails.application.routes.draw do
  resources :posts
end
`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("config/routes.rb", src, store)

	if len(got) != 6 {
		t.Fatalf("expected 6 contracts for resources, got %d; details: %+v", len(got), got)
	}

	expectedActions := map[string]bool{"index": false, "create": false, "show": false, "edit": false, "update": false, "destroy": false}
	for _, c := range got {
		if a, ok := c.Meta["action"].(string); ok {
			expectedActions[a] = true
		}
		if c.Meta["controller"] != "posts" {
			t.Errorf("controller = %v, want posts", c.Meta["controller"])
		}
	}
	for a, found := range expectedActions {
		if !found {
			t.Errorf("missing action: %s", a)
		}
	}
}

func TestHandlerBind_SupportedLanguages(t *testing.T) {
	ext := &handlerbind.HandlerBindExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "ruby" {
		t.Fatalf("expected [ruby], got %v", langs)
	}
}

func TestHandlerBind_NonRubyFile(t *testing.T) {
	src := []byte(`Route::get('/users', [UserController::class, 'index'])`)
	ext := &handlerbind.HandlerBindExtractor{}
	got := ext.Extract("routes/web.php", src, store)
	if len(got) != 0 {
		t.Fatalf("expected 0 contracts for non-ruby file, got %d", len(got))
	}
}

var store = memstore.NewMemoryStore(nil, nil)
