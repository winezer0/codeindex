package drupal_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/drupal"
)

func TestDrupalExtractor_SupportedLanguages(t *testing.T) {
	ext := &drupal.DrupalExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "php" {
		t.Fatalf("expected [php], got %v", langs)
	}
}

func TestDrupal_Routing(t *testing.T) {
	src := []byte(`drupal_node_view:
  path: '/node/{node}'
  defaults:
    _controller: 'Drupal\node\Controller\NodeController::view'
  methods: [GET]

drupal_user_edit:
  path: '/user/{user}/edit'
  defaults:
    _controller: 'Drupal\user\Controller\UserController::edit'
  methods: [GET, POST]

drupal_article_delete:
  path: '/article/{article}/delete'
  defaults:
    _controller: 'Drupal\node\Controller\NodeController::delete'
  methods: [DELETE]
`)
	ext := &drupal.DrupalExtractor{}
	got := ext.Extract("module.routing.yml", src, store)

	if len(got) != 3 {
		t.Fatalf("expected 3 contracts, got %d; details: %+v", len(got), got)
	}

	paths := map[string]bool{}
	for _, c := range got {
		paths[c.Meta["path"].(string)] = true
		if c.Type != contracts2.ContractHTTP {
			t.Errorf("type = %v, want http", c.Type)
		}
		if c.Role != contracts2.RoleProvider {
			t.Errorf("role = %v, want provider", c.Role)
		}
		if c.ID == "" {
			t.Error("contract ID should not be empty")
		}
		if fw, ok := c.Meta["framework"].(string); !ok || fw != "drupal" {
			t.Errorf("framework = %v, want drupal", c.Meta["framework"])
		}
		if lang, ok := c.Meta["language"].(string); !ok || lang != "php" {
			t.Errorf("language = %v, want php", c.Meta["language"])
		}
	}

	expectedPaths := []string{"/node/{node}", "/user/{user}/edit", "/article/{article}/delete"}
	for _, p := range expectedPaths {
		if !paths[p] {
			t.Errorf("expected path %q not found in results", p)
		}
	}

	if got, want := got[0].Meta["method"], "GET"; got != want {
		t.Errorf("method = %v, want %v", got, want)
	}
	if got, want := got[1].Meta["method"], "GET"; got != want {
		t.Errorf("method = %v, want %v", got, want)
	}
	if got, want := got[2].Meta["method"], "DELETE"; got != want {
		t.Errorf("method = %v, want %v", got, want)
	}

	if got, want := got[0].Meta["controller"], "Drupal\\node\\Controller\\NodeController::view"; got != want {
		t.Errorf("controller = %v, want %v", got, want)
	}
	if got, want := got[1].Meta["controller"], "Drupal\\user\\Controller\\UserController::edit"; got != want {
		t.Errorf("controller = %v, want %v", got, want)
	}
}

func TestDrupal_NonRoutingFile(t *testing.T) {
	src := []byte(`<?php
namespace Drupal\node\Controller;
class NodeController {
  public function view($node) { return []; }
}
`)
	ext := &drupal.DrupalExtractor{}
	got := ext.Extract("NodeController.php", src, store)
	if len(got) != 0 {
		t.Fatalf("expected 0 contracts for non-routing file, got %d", len(got))
	}
}

var store = memstore.NewMemoryStore(nil, nil)
