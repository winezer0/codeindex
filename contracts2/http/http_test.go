package http_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/http"
	"github.com/winezer0/parser/basetypes"
)

// TestHTTPExtractor_SupportedLanguages 验证支持的语言列表。
func TestHTTPExtractor_SupportedLanguages(t *testing.T) {
	ext := &http.HTTPExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 10 {
		t.Fatalf("expected at least 10 languages, got %d", len(langs))
	}
	for _, want := range []string{"go", "typescript", "python", "java"} {
		found := false
		for _, got := range langs {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing language: %s", want)
		}
	}
}

// TestHTTPExtractor_GinRoute 验证 Gin 路由检测。
func TestHTTPExtractor_GinRoute(t *testing.T) {
	src := []byte(`package main
import "github.com/gin-gonic/gin"
func setup(r *gin.Engine) {
	r.GET("/users", listUsers)
	r.POST("/users", createUser)
}
`)
	ext := &http.HTTPExtractor{}
	got := ext.Extract("main.go", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}

	methods := map[string]string{}
	for _, c := range got {
		if method, ok := c.Meta["method"].(string); ok {
			methods[method] = c.Meta["path"].(string)
		}
	}
	if methods["GET"] != "/users" {
		t.Errorf("GET path = %v, want /users", methods["GET"])
	}
	if methods["POST"] != "/users" {
		t.Errorf("POST path = %v, want /users", methods["POST"])
	}
}

// TestHTTPExtractor_StdlibHTTPClient 验证 Go 标准库 HTTP 客户端检测。
func TestHTTPExtractor_StdlibHTTPClient(t *testing.T) {
	src := []byte(`package main
import "net/http"
func call() {
	resp, _ := http.Get("https://api.example.com/users")
}
`)
	ext := &http.HTTPExtractor{}
	got := ext.Extract("main.go", src, nil, nil)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d; details: %+v", len(got), got)
	}

	c := got[0]
	if c.Role != contracts2.RoleConsumer {
		t.Errorf("role = %v, want consumer", c.Role)
	}
	if c.Type != contracts2.ContractHTTP {
		t.Errorf("type = %v, want http", c.Type)
	}
}

// TestHTTPExtractor_ExpressRoute 验证 Express.js 路由检测。
func TestHTTPExtractor_ExpressRoute(t *testing.T) {
	src := []byte(`const express = require('express');
const app = express();
app.get('/users', (req, res) => { res.json(users); });
app.post('/users', (req, res) => { res.json(createUser()); });
`)
	ext := &http.HTTPExtractor{}
	got := ext.Extract("app.js", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestHTTPExtractor_FastifyRoute 验证 Fastify 路由检测。
func TestHTTPExtractor_FastifyRoute(t *testing.T) {
	src := []byte(`fastify.get('/items', async (req, reply) => { return items; });
fastify.post('/items', async (req, reply) => { return createItem(); });
`)
	ext := &http.HTTPExtractor{}
	got := ext.Extract("routes.ts", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestHTTPExtractor_SpringRoute 验证 Spring Boot 路由检测。
func TestHTTPExtractor_SpringRoute(t *testing.T) {
	src := []byte(`@RestController
public class UserController {
	@GetMapping("/users")
	public List<User> list() { return userService.findAll(); }

	@PostMapping("/users")
	public User create(@RequestBody User user) { return userService.save(user); }
}
`)
	ext := &http.HTTPExtractor{}
	got := ext.Extract("UserController.java", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestHTTPExtractor_FlaskRoute 验证 Python Flask 路由检测。
func TestHTTPExtractor_FlaskRoute(t *testing.T) {
	src := []byte(`@app.route('/users', methods=['GET'])
def list_users():
    return jsonify(users)

@app.route('/users', methods=['POST'])
def create_user():
    return jsonify(create_user())
`)
	ext := &http.HTTPExtractor{}
	got := ext.Extract("routes.py", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestHTTPExtractor_AxiosConsumer 验证 axios HTTP 客户端检测。
func TestHTTPExtractor_AxiosConsumer(t *testing.T) {
	src := []byte(`import axios from 'axios';
axios.get('/api/users').then(r => r.data);
axios.post('/api/users', userData).then(r => r.data);
`)
	ext := &http.HTTPExtractor{}
	got := ext.Extract("api.ts", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestHTTPExtractor_ClientAlias 验证自定义别名检测。
func TestHTTPExtractor_ClientAlias(t *testing.T) {
	src := []byte(`func loadUser() {
	apiGet('/users/123')
	apiPost('/users', userData)
}
`)
	ext := &http.HTTPExtractor{ClientAliases: []string{"apiGet", "apiPost"}}
	got := ext.Extract("main.go", src, nil, nil)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}
}

// TestMakeContractID_Format 验证契约 ID 格式统一。
func TestMakeContractID_Format(t *testing.T) {
	id := contracts2.MakeContractID(contracts2.ContractHTTP, "GET /users", "GET", "", "/users")
	if id == "" {
		t.Fatal("empty contract ID")
	}

	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.Source != "http" {
		t.Errorf("Source = %q, want http", tn.Source)
	}
	if tn.NodeKind != basetypes.KindContract {
		t.Errorf("NodeKind = %q, want contract", tn.NodeKind)
	}
	if tn.Name != "GET /users" {
		t.Errorf("Name = %q, want GET /users", tn.Name)
	}
}

// TestNormalizeHTTPPath 验证路径标准化。
func TestNormalizeHTTPPath(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"", "/"},
		{"/users", "/users"},
		{"users", "/users"},
		{"/users/", "/users"},
		{"/users/123/", "/users/123"},
		{"https://api.example.com/users", "https://api.example.com/users"},
	}
	for _, tc := range cases {
		got := contracts2.NormalizeHTTPPath(tc.input)
		if got != tc.want {
			t.Errorf("NormalizeHTTPPath(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
