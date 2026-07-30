package indexer_test

import "testing"

// TestIndexerGitignoreFiltering verifies that repository .gitignore rules filter files and directories.
func TestIndexerGitignoreFiltering(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/gitignore").
		AddFile(".gitignore", "*.generated.go\nignored/\n").
		AddFile("keep.go", "package sample\nfunc Keep() {}\n").
		AddFile("drop.generated.go", "package sample\nfunc Generated() {}\n").
		AddFile("ignored/drop.go", "package ignored\nfunc Drop() {}\n")

	_, _, result := IndexFixture(t, fixture, DefaultConfig())
	if result.FileCount != 2 {
		t.Fatalf("FileCount = %d, want 2 (keep.go and go.mod)", result.FileCount)
	}
}
