package thrift_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/thrift"
)

// TestThriftExtractor_Consumer 验证 New<Service>Client 调用模式检测。
func TestThriftExtractor_Consumer(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		src      []byte
		wantLen  int
		wantMeta map[string]string
	}{
		{
			name:     "go client",
			filePath: "main.go",
			src: []byte(`package main
import "github.com/example/thrift/gen"
func main() {
	c := gen.NewUserClient(conn)
	c2 := gen.NewOrderClient(conn)
}
`),
			wantLen: 2,
			wantMeta: map[string]string{"User": "client", "Order": "client"},
		},
		{
			name:     "python style with New prefix",
			filePath: "app.py",
			src: []byte(`from thrift.gen import User
c = NewUserClient(protocol)
`),
			wantLen: 1,
		},
		{
			name:     "ts client",
			filePath: "client.ts",
			src: []byte(`import { Order } from './gen';
const c = NewOrderClient(transport);
const pc = NewPaymentClient(transport);
`),
			wantLen:  2,
			wantMeta: map[string]string{"Order": "client", "Payment": "client"},
		},
		{
			name:     "non-thrift go file",
			filePath: "util.go",
			src: []byte(`package util
func helper() string { return "hello" }
`),
			wantLen: 0,
		},
	}

	ext := &thrift.ThriftExtractor{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ext.Extract(tt.filePath, tt.src, nil, nil)
			if len(got) != tt.wantLen {
				t.Fatalf("expected %d contracts, got %d; details: %+v", tt.wantLen, len(got), got)
			}
			for _, c := range got {
				if c.Role != contracts2.RoleConsumer {
					t.Errorf("role = %v, want consumer", c.Role)
				}
				if c.Type != contracts2.ContractThrift {
					t.Errorf("type = %v, want thrift", c.Type)
				}
				svc, _ := c.Meta["service"].(string)
				kind, _ := c.Meta["kind"].(string)
				if kind != "client" {
					t.Errorf("meta.kind = %v, want client", kind)
				}
				if svc == "" {
					t.Errorf("meta.service should not be empty")
				}
			}
		})
	}
}
