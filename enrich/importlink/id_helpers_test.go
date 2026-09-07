package importlink

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestParseImportTarget(t *testing.T) {
	tests := []struct {
		name   string
		target string
		want   string
		ok     bool
	}{
		{
			name: "canonical prefers package name",
			target: basetypes.ToNode{
				NodeKind: basetypes.KindImport,
				Name:     "helper",
				PkgName:  "@/lib/helper",
			}.ToNodeID(),
			want: "@/lib/helper",
			ok:   true,
		},
		{
			name: "canonical falls back to name",
			target: basetypes.ToNode{
				NodeKind: basetypes.KindImport,
				Name:     "@/lib/helper",
			}.ToNodeID(),
			want: "@/lib/helper",
			ok:   true,
		},
		{name: "legacy target is unsupported", target: "UNRS::import:@/lib/helper", want: "", ok: false},
		{
			name:   "non import node",
			target: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "helper"}.ToNodeID(),
			want:   "",
			ok:     false,
		},
		{name: "ordinary node ID", target: "src/lib/helper.ts", want: "", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseImportTarget(tt.target)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("ParseImportTarget(%q) = %q, %t; want %q, %t", tt.target, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestExternalModuleNodeUsesImportPathAsQualName(t *testing.T) {
	edge := &basetypes.Edge{To: basetypes.ToNode{Language: basetypes.LanguageGo}.ToNodeID()}
	node := externalModuleNode(edge, "net/http")
	if node.QualName != "net/http" {
		t.Fatalf("QualName = %q, want net/http", node.QualName)
	}
	if parsed := basetypes.ToNodeFromID(node.ID); parsed.QualName != node.QualName {
		t.Fatalf("ID qualified name = %q, node = %q", parsed.QualName, node.QualName)
	}
}
