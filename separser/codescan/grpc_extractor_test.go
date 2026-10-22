package codescan

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// TestGRPCExtractor_ProtoFile verifies .proto file service definition extraction.
func TestGRPCExtractor_ProtoFile(t *testing.T) {
	src := `syntax = "proto3";
package users;
service UserService {
	rpc GetUser(GetUserRequest) returns (User);
	rpc ListUsers(ListUsersRequest) returns (stream User);
}`
	store := memstore.New()
	g := &GRPCExtractor{}
	contracts := g.Extract(context.Background(), "user.proto", []byte(src), store)
	if len(contracts) != 2 {
		t.Fatalf("expected 2 gRPC contracts, got %d", len(contracts))
	}
	if contracts[0].Type != contractmodel.ContractGRPC {
		t.Fatalf("expected ContractGRPC, got %s", contracts[0].Type)
	}
}

// TestGRPCExtractor_NoMatch verifies that non-gRPC code produces no contracts.
func TestGRPCExtractor_NoMatch(t *testing.T) {
	src := `package main
func hello() {}`
	store := memstore.New()
	g := &GRPCExtractor{}
	contracts := g.Extract(context.Background(), "main.go", []byte(src), store)
	if len(contracts) != 0 {
		t.Fatalf("expected 0 gRPC contracts, got %d", len(contracts))
	}
}

// TestGRPCExtractor_ConsumerUsesConstructorService retains the client service identity.
func TestGRPCExtractor_ConsumerUsesConstructorService(t *testing.T) {
	src := `package main
func call(ctx context.Context, conn *grpc.ClientConn) {
	userClient := pb.NewUserServiceClient(conn)
	userClient.GetUser(ctx, req)
}`
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "call", Kind: basetypes.KindFunction, Name: "call", FilePath: "client.go", StartLine: 2})
	contracts := (&GRPCExtractor{}).Extract(context.Background(), "client.go", []byte(src), store)
	got := findTestContract(contracts, contractmodel.ContractGRPC, contractmodel.RoleConsumer)
	if got == nil {
		t.Fatal("expected gRPC consumer contract")
	}
	if got.Meta[basetypes.MetaService] != "UserService" {
		t.Fatalf("expected service UserService, got %#v", got.Meta[basetypes.MetaService])
	}
	if got.Meta[basetypes.MetaMethod] != "GetUser" {
		t.Fatalf("expected method GetUser, got %#v", got.Meta[basetypes.MetaMethod])
	}
}

// TestGRPCExtractor_NestCodeFirstProviders preserves explicit provider declarations.
func TestGRPCExtractor_NestCodeFirstProviders(t *testing.T) {
	src := []byte(`import { GrpcMethod, GrpcStreamMethod } from '@nestjs/microservices';
class HeroesController {
  @GrpcMethod('HeroesService', 'FindOne')
  findOne(data: unknown) { return data; }

  @GrpcStreamMethod('HeroesService', 'Watch')
  watch(data: unknown) { return data; }
}`)
	store := memstore.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "heroes.ts", Kind: basetypes.KindFile, FilePath: "heroes.ts", Language: basetypes.LanguageTypeScript})
	contracts := (&GRPCExtractor{}).Extract(context.Background(), "heroes.ts", src, store)
	if len(contracts) != 2 {
		t.Fatalf("expected 2 NestJS gRPC providers, got %#v", contracts)
	}
	want := map[string]bool{"grpc::HeroesService::FindOne": false, "grpc::HeroesService::Watch": false}
	for _, contract := range contracts {
		if _, ok := want[contract.ID]; ok {
			want[contract.ID] = true
			if contract.Meta[basetypes.MetaFramework] != basetypes.FrameworkNestJS || contract.Meta[basetypes.MetaTransport] != "grpc" {
				t.Fatalf("NestJS gRPC metadata = %#v", contract.Meta)
			}
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("missing NestJS gRPC provider %s", id)
		}
	}
}
