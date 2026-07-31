package importconfig

import "testing"

func TestBuildMappings(t *testing.T) {
	tests := []struct {
		name    string
		entries []Entry
		want    string
		wantErr bool
	}{
		{name: "go package name", entries: []Entry{{Language: "go", ImportPath: "github.com/winezer0/go-gitignore", PackageName: "anyignore"}}, want: "anyignore"},
		{name: "duplicate", entries: []Entry{{Language: "go", ImportPath: "x", PackageName: "a"}, {Language: "go", ImportPath: "x", PackageName: "b"}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildMappings(tt.entries)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v", err)
			}
			name, found := got.PackageName("go", "github.com/winezer0/go-gitignore")
			if !tt.wantErr && (!found || name != tt.want) {
				t.Fatalf("mapping = %q", name)
			}
		})
	}
}
