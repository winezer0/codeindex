package routeprefix

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
)

// TestJoinRouterPrefixes_FastAPI 验证 FastAPI 框架前缀检测与拼接。
func TestJoinRouterPrefixes_FastAPI(t *testing.T) {
	src := []byte(`from fastapi import APIRouter

router = APIRouter(prefix="/api/v1")

@router.get("/users")
def list_users():
    pass
`)
	reg := contracts2.NewRegistry()
	filePath := "main.py"
	reg.Add(contracts2.Contract{
		ID:        "orig-1",
		Type:      contracts2.ContractHTTP,
		Role:      contracts2.RoleProvider,
		FilePath:  filePath,
		Meta:      map[string]any{"path": "/users", "method": "GET"},
		Confidence: 0.95,
	})

	srcFor := func(fp string) []byte {
		if fp == filePath {
			return src
		}
		return nil
	}

	JoinRouterPrefixes(reg, []string{filePath}, srcFor)

	contracts := reg.ByFile(filePath)
	if len(contracts) != 1 {
		t.Fatalf("ByFile returned %d contracts, want 1", len(contracts))
	}
	if contracts[0].Meta["path"] != "/api/v1/users" {
		t.Errorf("Meta[path] = %q, want %q", contracts[0].Meta["path"], "/api/v1/users")
	}
}

// TestJoinRouterPrefixes_FastAPIInclude 验证 FastAPI include_router 前缀拼接。
func TestJoinRouterPrefixes_FastAPIInclude(t *testing.T) {
	src := []byte(`from fastapi import FastAPI, APIRouter

user_router = APIRouter()

app = FastAPI()
app.include_router(user_router, prefix="/users")
`)
	reg := contracts2.NewRegistry()
	filePath := "app.py"
	reg.Add(contracts2.Contract{
		ID:        "orig-include",
		Type:      contracts2.ContractHTTP,
		Role:      contracts2.RoleProvider,
		FilePath:  filePath,
		Meta:      map[string]any{"path": "/list", "method": "GET"},
		Confidence: 0.9,
	})

	srcFor := func(fp string) []byte {
		if fp == filePath {
			return src
		}
		return nil
	}

	JoinRouterPrefixes(reg, []string{filePath}, srcFor)

	contracts := reg.ByFile(filePath)
	if len(contracts) != 1 {
		t.Fatalf("ByFile returned %d contracts, want 1", len(contracts))
	}
	if contracts[0].Meta["path"] != "/users/list" {
		t.Errorf("Meta[path] = %q, want %q", contracts[0].Meta["path"], "/users/list")
	}
}

// TestJoinRouterPrefixes_Express 验证 Express 框架 app.use 前缀拼接。
func TestJoinRouterPrefixes_Express(t *testing.T) {
	src := []byte(`const express = require('express');
const router = express.Router();

app.use('/api', router);

router.get('/health', (req, res) => {});
`)
	reg := contracts2.NewRegistry()
	filePath := "server.js"
	reg.Add(contracts2.Contract{
		ID:        "orig-express",
		Type:      contracts2.ContractHTTP,
		Role:      contracts2.RoleProvider,
		FilePath:  filePath,
		Meta:      map[string]any{"path": "/health", "method": "GET"},
		Confidence: 0.9,
	})

	srcFor := func(fp string) []byte {
		if fp == filePath {
			return src
		}
		return nil
	}

	JoinRouterPrefixes(reg, []string{filePath}, srcFor)

	contracts := reg.ByFile(filePath)
	if len(contracts) != 1 {
		t.Fatalf("ByFile returned %d contracts, want 1", len(contracts))
	}
	if contracts[0].Meta["path"] != "/api/health" {
		t.Errorf("Meta[path] = %q, want %q", contracts[0].Meta["path"], "/api/health")
	}
}

// TestJoinRouterPrefixes_NestJS 验证 NestJS 框架 @Controller 前缀拼接。
func TestJoinRouterPrefixes_NestJS(t *testing.T) {
	src := []byte(`import { Controller, Get } from '@nestjs/common';

@Controller('api/v1')
export class UsersController {
  @Get('list')
  findAll() {}
}
`)
	reg := contracts2.NewRegistry()
	filePath := "users.controller.ts"
	reg.Add(contracts2.Contract{
		ID:        "orig-nest",
		Type:      contracts2.ContractHTTP,
		Role:      contracts2.RoleProvider,
		FilePath:  filePath,
		Meta:      map[string]any{"path": "/list", "method": "GET"},
		Confidence: 0.9,
	})

	srcFor := func(fp string) []byte {
		if fp == filePath {
			return src
		}
		return nil
	}

	JoinRouterPrefixes(reg, []string{filePath}, srcFor)

	contracts := reg.ByFile(filePath)
	if len(contracts) != 1 {
		t.Fatalf("ByFile returned %d contracts, want 1", len(contracts))
	}
	if contracts[0].Meta["path"] != "/api/v1/list" {
		t.Errorf("Meta[path] = %q, want %q", contracts[0].Meta["path"], "/api/v1/list")
	}
}

// TestApplyPrefix 验证 ApplyPrefix 函数对所有契约应用前缀。
func TestApplyPrefix(t *testing.T) {
	tests := []struct {
		name     string
		contracts []contracts2.Contract
		prefix   string
		wantPath string
	}{
		{
			name: "multi_segment_prefix",
			contracts: []contracts2.Contract{
				{ID: "a", Meta: map[string]any{"path": "/users", "method": "GET"}},
			},
			prefix:   "/api/v1",
			wantPath: "/api/v1/users",
		},
		{
			name: "single_segment_prefix",
			contracts: []contracts2.Contract{
				{ID: "b", Meta: map[string]any{"path": "/health", "method": "GET"}},
			},
			prefix:   "/v2",
			wantPath: "/v2/health",
		},
		{
			name: "empty_prefix",
			contracts: []contracts2.Contract{
				{ID: "c", Meta: map[string]any{"path": "/items", "method": "POST"}},
			},
			prefix:   "",
			wantPath: "/items",
		},
		{
			name: "no_path_meta",
			contracts: []contracts2.Contract{
				{ID: "d", Meta: map[string]any{"method": "GET"}},
			},
			prefix: "/api",
			wantPath: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ApplyPrefix(tt.contracts, tt.prefix)
			if len(result) != 1 {
				t.Fatalf("ApplyPrefix returned %d contracts, want 1", len(result))
			}
			got, _ := result[0].Meta["path"].(string)
			if got != tt.wantPath {
				t.Errorf("Meta[path] = %q, want %q", got, tt.wantPath)
			}
		})
	}
}

// TestJoinPrefix 验证 JoinPrefix 函数的边界行为。
func TestJoinPrefix(t *testing.T) {
	tests := []struct {
		prefix string
		path   string
		want   string
	}{
		{"/api", "/users", "/api/users"},
		{"/api/", "users", "/api/users"},
		{"", "users", "/users"},
		{"/api/v1", "", "/api/v1/"},
	}

	for _, tt := range tests {
		got := JoinPrefix(tt.prefix, tt.path)
		if got != tt.want {
			t.Errorf("JoinPrefix(%q, %q) = %q, want %q", tt.prefix, tt.path, got, tt.want)
		}
	}
}

// TestDetectCommonPrefix 验证共同前缀检测。
func TestDetectCommonPrefix(t *testing.T) {
	tests := []struct {
		name  string
		paths []string
		want  string
	}{
		{
			name:  "empty",
			paths: []string{},
			want:  "",
		},
		{
			name:  "common_dir",
			paths: []string{"src/api/users.go", "src/api/orders.go"},
			want:  "src/api",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectCommonPrefix(tt.paths)
			if got != tt.want {
				t.Errorf("DetectCommonPrefix() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestFastAPIDetector 验证 FastAPI 检测器提取前缀声明。
func TestFastAPIDetector(t *testing.T) {
	src := []byte(`router = APIRouter(prefix="/api/v2")
`)
	d := FastAPIDetector{}
	prefixes := d.Detect("test.py", src)
	if len(prefixes) != 1 {
		t.Fatalf("Detect returned %d prefixes, want 1", len(prefixes))
	}
	if prefixes[0].Prefix != "/api/v2" {
		t.Errorf("Prefix = %q, want %q", prefixes[0].Prefix, "/api/v2")
	}
	if prefixes[0].Name != "router" {
		t.Errorf("Name = %q, want %q", prefixes[0].Name, "router")
	}
	if prefixes[0].IsMount {
		t.Errorf("IsMount = false expected for APIRouter constructor")
	}
}

// TestExpressDetector 验证 Express 检测器提取挂载前缀。
func TestExpressDetector(t *testing.T) {
	src := []byte(`app.use('/api', router);
`)
	d := ExpressDetector{}
	prefixes := d.Detect("test.js", src)
	if len(prefixes) != 1 {
		t.Fatalf("Detect returned %d prefixes, want 1", len(prefixes))
	}
	if prefixes[0].Prefix != "/api" {
		t.Errorf("Prefix = %q, want %q", prefixes[0].Prefix, "/api")
	}
	if !prefixes[0].IsMount {
		t.Errorf("IsMount = true expected for app.use")
	}
}

// TestNestJSDetector 验证 NestJS 检测器提取 Controller 前缀。
func TestNestJSDetector(t *testing.T) {
	src := []byte(`@Controller('api/v1')
export class UsersController {}
`)
	d := NestJSDetector{}
	prefixes := d.Detect("test.ts", src)
	if len(prefixes) != 1 {
		t.Fatalf("Detect returned %d prefixes, want 1", len(prefixes))
	}
	if prefixes[0].Prefix != "/api/v1" {
		t.Errorf("Prefix = %q, want %q", prefixes[0].Prefix, "/api/v1")
	}
	if prefixes[0].Name != "UsersController" {
		t.Errorf("Name = %q, want %q", prefixes[0].Name, "UsersController")
	}
}

// TestRouterPrefixStruct 验证 RouterPrefix 结构体字段。
func TestRouterPrefixStruct(t *testing.T) {
	rp := RouterPrefix{
		Prefix:  "/api",
		Name:    "router",
		Line:    5,
		IsMount: true,
	}
	if rp.Prefix != "/api" || rp.Name != "router" || rp.Line != 5 || !rp.IsMount {
		t.Errorf("RouterPrefix fields not set correctly: %+v", rp)
	}
}
