package filebrowser

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBrowseFiltersAndSortsEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"codeindex.sqlite", "codeindex.with-tests.sqlite", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	listing, err := Browse(root, Options{IncludeDirectories: true, AllowedFileNames: []string{"codeindex.sqlite", "codeindex.with-tests.sqlite"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{Name: "src", Path: filepath.Join(root, "src"), Kind: EntryDirectory},
		{Name: "codeindex.sqlite", Path: filepath.Join(root, "codeindex.sqlite"), Kind: EntryFile},
		{Name: "codeindex.with-tests.sqlite", Path: filepath.Join(root, "codeindex.with-tests.sqlite"), Kind: EntryFile},
	}
	if !reflect.DeepEqual(listing.Entries, want) {
		t.Fatalf("entries = %#v, want %#v", listing.Entries, want)
	}
	if listing.Path != root || listing.Parent == "" {
		t.Fatalf("listing path=%q parent=%q", listing.Path, listing.Parent)
	}
}

func TestBrowseDirectoryModeOmitsFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "codeindex.sqlite"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	listing, err := Browse(root, Options{IncludeDirectories: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 1 || listing.Entries[0].Kind != EntryDirectory {
		t.Fatalf("entries = %#v, want one directory", listing.Entries)
	}
}

func TestBrowseFileModeListsRegularFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	listing, err := Browse(root, Options{IncludeFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 1 || listing.Entries[0].Kind != EntryFile || listing.Entries[0].Name != "main.go" {
		t.Fatalf("entries = %#v, want main.go", listing.Entries)
	}
}

func TestBrowseReturnsLocationsForEmptyPath(t *testing.T) {
	listing, err := Browse("", Options{IncludeDirectories: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Locations) == 0 {
		t.Fatal("expected at least one starting location")
	}
}

func TestBrowseRejectsNonDirectoryAndInvalidOptions(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Browse(file, Options{IncludeDirectories: true}); !errors.Is(err, ErrNotDirectory) {
		t.Fatalf("non-directory error = %v", err)
	}
	if _, err := Browse(t.TempDir(), Options{}); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("invalid options error = %v", err)
	}
}
