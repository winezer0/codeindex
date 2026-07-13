package projectdetect

import (
	"os"
	"path/filepath"
	"testing"
)

// 用临时目录构造项目结构，验证向上查找标记文件的逻辑。
func TestDetectProjectID(t *testing.T) {
	tmpDir := t.TempDir()

	// 构造: tmpDir/apps/payment/go.mod 和 tmpDir/apps/order/go.mod
	paymentDir := filepath.Join(tmpDir, "apps", "payment")
	orderDir := filepath.Join(tmpDir, "apps", "order")
	if err := os.MkdirAll(paymentDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(orderDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paymentDir, "go.mod"), []byte("module payment"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orderDir, "composer.json"), []byte(`{}`), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		filePath string
		want     string
	}{
		{
			name:     "payment file finds go.mod in same dir",
			filePath: filepath.Join(paymentDir, "handler.go"),
			want:     "payment",
		},
		{
			name:     "nested payment file finds go.mod in parent dir",
			filePath: filepath.Join(paymentDir, "internal", "util.go"),
			want:     "payment",
		},
		{
			name:     "order file finds composer.json",
			filePath: filepath.Join(orderDir, "index.php"),
			want:     "order",
		},
		{
			name:     "file outside any project markers",
			filePath: filepath.Join(tmpDir, "README.md"),
			want:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectProjectID(tt.filePath)
			if got != tt.want {
				t.Errorf("DetectProjectID(%q) = %q, want %q", tt.filePath, got, tt.want)
			}
		})
	}
}

// TestDetectProjectID_EmptyPath 空路径不 panic。
func TestDetectProjectID_EmptyPath(t *testing.T) {
	if got := DetectProjectID(""); got != "" {
		t.Errorf("DetectProjectID(\"\") = %q, want empty", got)
	}
}

// TestProjectMarkers_NonEmpty 标记文件列表不为空。
func TestProjectMarkers_NonEmpty(t *testing.T) {
	if len(ProjectMarkers) == 0 {
		t.Error("ProjectMarkers should not be empty")
	}
}
