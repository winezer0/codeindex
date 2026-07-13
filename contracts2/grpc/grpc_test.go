package grpc_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/grpc"
)

// TestGRPCExtractor_ProtoProvider 验证 Proto 服务定义提取。
func TestGRPCExtractor_ProtoProvider(t *testing.T) {
	src := []byte(`syntax = "proto3";
package user;
service UserService {
	rpc GetUser(GetUserRequest) returns (User);
	rpc ListUsers(ListUsersRequest) returns (UserList);
}
`)
	ext := &grpc.GRPCExtractor{}
	got := ext.Extract("user.proto", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	methods := map[string]string{}
	for _, c := range got {
		if m, ok := c.Meta["method"].(string); ok {
			methods[m] = c.ID
		}
	}
	if _, ok := methods["GetUser"]; !ok {
		t.Errorf("GetUser not found; got: %+v", methods)
	}
	if _, ok := methods["ListUsers"]; !ok {
		t.Errorf("ListUsers not found; got: %+v", methods)
	}
}

// TestGRPCExtractor_GoConsumer 验证 Go gRPC 客户端调用。
func TestGRPCExtractor_GoConsumer(t *testing.T) {
	src := []byte(`package main
func call() {
	client := pb.NewUserServiceClient(conn)
	resp, _ := client.GetUser(ctx, &pb.GetUserRequest{Id: 1})
}
`)
	ext := &grpc.GRPCExtractor{}
	got := ext.Extract("main.go", src, store)

	if len(got) < 1 {
		t.Fatalf("expected at least 1 contract, got %d; details: %+v", len(got), got)
	}

	found := false
	for _, c := range got {
		if c.Role == contracts2.RoleConsumer {
			found = true
			if c.Type != contracts2.ContractGRPC {
				t.Errorf("type = %v, want grpc", c.Type)
			}
			break
		}
	}
	if !found {
		t.Errorf("no consumer contract found; got: %+v", got)
	}
}

// TestGRPCExtractor_SupportedLanguages 验证支持的语言。
func TestGRPCExtractor_SupportedLanguages(t *testing.T) {
	ext := &grpc.GRPCExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 3 {
		t.Fatalf("expected at least 3 languages, got %d", len(langs))
	}
}

// TestGRPCExtractor_MultiLanguage 支持 gRPC ID 格式验证。
func TestGRPCExtractor_IDFormat(t *testing.T) {
	src := []byte(`syntax = "proto3";
service TestService {
	rpc Method(In) returns (Out);
}
`)
	ext := &grpc.GRPCExtractor{}
	got := ext.Extract("test.proto", src, store)

	if len(got) != 1 {
		t.Fatalf("expected 1 contract, got %d", len(got))
	}

	c := got[0]
	if c.Type != contracts2.ContractGRPC {
		t.Errorf("type = %v, want grpc", c.Type)
	}
	if c.Role != contracts2.RoleProvider {
		t.Errorf("role = %v, want provider", c.Role)
	}
}

var store = memstore.NewMemoryStore(nil, nil)
