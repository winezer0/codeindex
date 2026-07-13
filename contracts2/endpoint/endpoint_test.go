package endpoint_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2/endpoint"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
)

// mockResolver 是 Resolver 接口的简单内存实现。
type mockResolver struct {
	consts map[string]string
}

// ResolveConst 从内存映射中查找常量值。
func (m *mockResolver) ResolveConst(name string) (value string, ok bool) {
	v, ok := m.consts[name]
	return v, ok
}

func TestResolvePath(t *testing.T) {
	resolver := &mockResolver{
		consts: map[string]string{
			"userPath": "/users",
		},
	}

	tests := []struct {
		name     string
		raw      string
	 resolver endpoint.Resolver
		want     string
	}{
		{
			name: "string literal double quote",
			raw:  `"/api/users"`,
			want: "/api/users",
		},
		{
			name: "string literal single quote",
			raw:  `'/health'`,
			want: "/health",
		},
		{
			name: "full URL",
			raw:  "http://api.example.com/users",
			want: "http://api.example.com/users",
		},
		{
			name:     "const reference found",
			raw:      "userPath",
			resolver: resolver,
			want:     "/users",
		},
		{
			name:     "const reference not found",
			raw:      "unknownPath",
			resolver: resolver,
			want:     "",
		},
		{
			name: "composite literal",
			raw:  "&sqs.SendMessageInput{}",
			want: "&sqs.SendMessageInput{}",
		},
		{
			name: "empty string",
			raw:  "",
			want: "",
		},
		{
			name: "whitespace only",
			raw:  "   ",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := endpoint.ResolvePath(tt.raw, tt.resolver)
			if got != tt.want {
				t.Errorf("ResolvePath(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestExtractPathFromArgs(t *testing.T) {
	tests := []struct {
		name  string
		args  string
		want  string
		wantOk bool
	}{
		{
			name:   "simple string arg",
			args:   `publish("order.created", data)`,
			want:   "order.created",
			wantOk: true,
		},
		{
			name:   "no string literal",
			args:   "publish(topic, data)",
			want:   "",
			wantOk: false,
		},
		{
			name:   "single quote arg",
			args:   `emit('user.created', payload)`,
			want:   "user.created",
			wantOk: true,
		},
		{
			name:   "empty args",
			args:   "fn()",
			want:   "",
			wantOk: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := endpoint.ExtractPathFromArgs(tt.args)
			if ok != tt.wantOk {
				t.Errorf("ExtractPathFromArgs(%q) ok = %v, want %v", tt.args, ok, tt.wantOk)
			}
			if got != tt.want {
				t.Errorf("ExtractPathFromArgs(%q) = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}

func TestNodeResolver_ResolveConst(t *testing.T) {
	nodeResolver := resolver.NewNodeResolver()

	// 注册 const 节点（Meta 方式）
	nodeResolver.AddNode(&basetypes.Node{
		ID:       "node1",
		Kind:     basetypes.KindConstant,
		Name:     "basePath",
		FilePath: "config/constants.go",
		Meta: map[string]any{
			"const_name":  "basePath",
			"const_value": "/api/v1",
		},
	})

	// 注册 const 节点（KindConstant + Meta value 方式）
	nodeResolver.AddNode(&basetypes.Node{
		ID:       "node2",
		Kind:     basetypes.KindConstant,
		Name:     "orderPath",
		FilePath: "config/routes.go",
		Meta: map[string]any{
			"value": "/orders",
		},
	})

	tests := []struct {
		name     string
		constName string
		filePath string
		want     string
		wantOk   bool
	}{
		{
			name:      "find by meta const_name/value",
			constName: "basePath",
			filePath:  "config/constants.go",
			want:      "/api/v1",
			wantOk:    true,
		},
		{
			name:      "find by KindConstant name + meta value",
			constName: "orderPath",
			filePath:  "other/file.go",
			want:      "/orders",
			wantOk:    true,
		},
		{
			name:      "not found",
			constName: "missing",
			filePath:  "config/constants.go",
			want:      "",
			wantOk:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := nodeResolver.ResolveConst(tt.constName, tt.filePath)
			if ok != tt.wantOk {
				t.Errorf("ResolveConst(%q) ok = %v, want %v", tt.constName, ok, tt.wantOk)
			}
			if got != tt.want {
				t.Errorf("ResolveConst(%q) = %q, want %q", tt.constName, got, tt.want)
			}
		})
	}
}

func TestNodeResolver_AddNode_Nil(t *testing.T) {
	r := resolver.NewNodeResolver()
	// 添加 nil 节点不应 panic
	r.AddNode(nil) //nolint:staticcheck // verify no panic on nil input
}

func TestResolvePath_NilResolver(t *testing.T) {
	// nil resolver 遇到标识符引用应返回空字符串
	got := endpoint.ResolvePath("somePath", nil)
	if got != "" {
		t.Errorf("ResolvePath with nil resolver = %q, want empty string", got)
	}
}
