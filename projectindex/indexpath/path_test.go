package indexpath

import "testing"

func TestFileNameSeparatesTestFilePolicies(t *testing.T) {
	if got := FileName(false); got != DefaultFileName {
		t.Fatalf("FileName(false) = %q", got)
	}
	if got := FileName(true); got != IncludeTestsFileName {
		t.Fatalf("FileName(true) = %q", got)
	}
	if !IsFileName(DefaultFileName) || !IsFileName(IncludeTestsFileName) || IsFileName("other.sqlite") {
		t.Fatal("IsFileName() policy mismatch")
	}
}
