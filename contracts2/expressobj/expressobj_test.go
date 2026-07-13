package expressobj_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/expressobj"
)

// TestExpressObj_Chain 验证 Express 链式路由提取。
func TestExpressObj_Chain(t *testing.T) {
	src := []byte(`import express from 'express'
const app = express()
app.route('/users').get(listUsers).post(createUser)
app.route('/users/:id').get(getUser).put(updateUser)
`)
	ext := &expressobj.ExpressObjExtractor{}
	got := ext.Extract("routes.js", src, store)

	if len(got) != 4 {
		t.Fatalf("expected 4 contracts, got %d: %+v", len(got), got)
	}

	expected := map[string]bool{
		"GET /users":     false,
		"POST /users":    false,
		"GET /users/:id": false,
		"PUT /users/:id": false,
	}
	for _, c := range got {
		key := c.Meta["method"].(string) + " " + c.Meta["path"].(string)
		if _, ok := expected[key]; !ok {
			t.Errorf("unexpected contract: %s", key)
		}
		expected[key] = true
		if c.Role != contracts2.RoleProvider {
			t.Errorf("expected RoleProvider, got %s", c.Role)
		}
		if c.Meta["framework"] != "express" {
			t.Errorf("expected framework express, got %v", c.Meta["framework"])
		}
	}
	for k, v := range expected {
		if !v {
			t.Errorf("missing contract: %s", k)
		}
	}
}

// TestExpressObj_ObjectRoute 验证 Fastify/Hapi 对象路由提取。
func TestExpressObj_ObjectRoute(t *testing.T) {
	src := []byte(`const fastify = require('fastify')()
server.route({ method: 'GET', url: '/users', handler: listUsers })
server.route({ method: 'POST', url: '/login', handler: login })
`)
	ext := &expressobj.ExpressObjExtractor{}
	got := ext.Extract("server.js", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d: %+v", len(got), got)
	}

	found := map[string]string{}
	for _, c := range got {
		key := c.Meta["method"].(string)
		found[key] = c.Meta["path"].(string)
		if c.Meta["framework"] != "fastify" {
			t.Errorf("expected framework fastify, got %v", c.Meta["framework"])
		}
	}
	if found["GET"] != "/users" {
		t.Errorf("expected GET /users, got GET %s", found["GET"])
	}
	if found["POST"] != "/login" {
		t.Errorf("expected POST /login, got POST %s", found["POST"])
	}
}

// TestExpressObj_MultiMethod 验证多方法数组路由提取。
func TestExpressObj_MultiMethod(t *testing.T) {
	src := []byte(`const fastify = require('fastify')()
server.route({ method: ['GET','POST'], url: '/users', handler: handler })
{ method: 'PUT', url: '/health', handler: hello }
`)
	ext := &expressobj.ExpressObjExtractor{}
	got := ext.Extract("server.js", src, store)

	if len(got) != 3 {
		t.Fatalf("expected 3 contracts, got %d: %+v", len(got), got)
	}

	methods := map[string]string{}
	for _, c := range got {
		methods[c.Meta["method"].(string)] = c.Meta["path"].(string)
	}
	if methods["GET"] != "/users" {
		t.Errorf("expected GET /users")
	}
	if methods["POST"] != "/users" {
		t.Errorf("expected POST /users")
	}
	if methods["PUT"] != "/health" {
		t.Errorf("expected PUT /health")
	}
}

var store = memstore.NewMemoryStore(nil, nil)
