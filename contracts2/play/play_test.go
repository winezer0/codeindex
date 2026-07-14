package play_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/play"
)

func TestPlayExtractor_SupportedLanguages(t *testing.T) {
	ext := &play.PlayExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 1 || langs[0] != "scala" {
		t.Fatalf("expected [scala], got %v", langs)
	}
}

func TestPlay_Routing(t *testing.T) {
	src := []byte(`GET     /users                       controllers.UserController.list
POST    /users                       controllers.UserController.create
GET     /users/:id                   controllers.UserController.show
PUT     /users/:id                   controllers.UserController.update
DELETE  /users/:id                   controllers.UserController.delete
`)
	ext := &play.PlayExtractor{}
	got := ext.Extract("conf/routes", src, store)

	if len(got) != 5 {
		t.Fatalf("expected 5 contracts, got %d; details: %+v", len(got), got)
	}

	type route struct {
		method string
		path   string
		ctrl   string
	}
	expected := map[string]route{
		"GET /users":         {method: "GET", path: "/users", ctrl: "controllers.UserController.list"},
		"POST /users":        {method: "POST", path: "/users", ctrl: "controllers.UserController.create"},
		"GET /users/{p1}":    {method: "GET", path: "/users/{p1}", ctrl: "controllers.UserController.show"},
		"PUT /users/{p1}":    {method: "PUT", path: "/users/{p1}", ctrl: "controllers.UserController.update"},
		"DELETE /users/{p1}": {method: "DELETE", path: "/users/{p1}", ctrl: "controllers.UserController.delete"},
	}

	for _, c := range got {
		key := c.Meta["method"].(string) + " " + c.Meta["path"].(string)
		exp, ok := expected[key]
		if !ok {
			t.Errorf("unexpected route %q", key)
			continue
		}
		if c.Meta["controller"] != exp.ctrl {
			t.Errorf("for %s: controller = %q, want %q", key, c.Meta["controller"], exp.ctrl)
		}
		if c.Type != contracts2.ContractHTTP {
			t.Errorf("type = %v, want http", c.Type)
		}
		if c.Role != contracts2.RoleProvider {
			t.Errorf("role = %v, want provider", c.Role)
		}
		if fw, ok := c.Meta["framework"].(string); !ok || fw != "play" {
			t.Errorf("framework = %v, want play", c.Meta["framework"])
		}
		if lang, ok := c.Meta["language"].(string); !ok || lang != "scala" {
			t.Errorf("language = %v, want scala", c.Meta["language"])
		}
		if c.ID == "" {
			t.Errorf("contract ID should not be empty for %q", key)
		}
	}

	gotKey := got[0].Meta["method"].(string) + " " + got[0].Meta["path"].(string)
	if _, ok := expected[gotKey]; !ok {
		t.Errorf("first contract key %q not in expected routes", gotKey)
	}
}

func TestPlay_NonRoutesFile(t *testing.T) {
	src := []byte(`package controllers
import play.api.mvc._
class HomeController extends Controller {
  def index = Action { Ok("Hello") }
}
`)
	ext := &play.PlayExtractor{}
	got := ext.Extract("HomeController.scala", src, store)
	if len(got) != 0 {
		t.Fatalf("expected 0 contracts for non-routes file, got %d", len(got))
	}
}

var store = memstore.NewMemoryStore(nil, nil)
