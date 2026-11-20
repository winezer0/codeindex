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

func TestBrowseRestrictsNavigationToConfiguredRoots(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "project")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	options := Options{IncludeDirectories: true, Roots: []string{root, root}}

	initial, err := Browse("", options)
	if err != nil || len(initial.Locations) != 1 || initial.Locations[0].Path != root {
		t.Fatalf("initial listing = %#v, %v", initial, err)
	}
	listing, err := Browse(root, options)
	if err != nil || listing.Path != root || listing.Parent != "" || len(listing.Entries) != 1 {
		t.Fatalf("root listing = %#v, %v", listing, err)
	}
	if listing.Entries[0].Path != child {
		t.Fatalf("entry path = %q, want %q", listing.Entries[0].Path, child)
	}
	if _, err = Browse(outside, options); !errors.Is(err, ErrOutsideRoots) {
		t.Fatalf("outside browse error = %v", err)
	}
	if _, err = ResolvePath(outside, options.Roots); !errors.Is(err, ErrOutsideRoots) {
		t.Fatalf("outside path error = %v", err)
	}
}

func TestValidateRootsRejectsRelativeAndNonDirectoryPaths(t *testing.T) {
	file := filepath.Join(t.TempDir(), "source.go")
	if err := os.WriteFile(file, []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"relative", file} {
		t.Run(root, func(t *testing.T) {
			if _, err := CanonicalRoots([]string{root}); err == nil {
				t.Fatalf("CanonicalRoots(%q) error = nil", root)
			}
		})
	}
}

func TestBrowseFiltersSymlinksOutsideConfiguredRoots(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "external")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}
	listing, err := Browse(root, Options{IncludeDirectories: true, Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 0 {
		t.Fatalf("outside symlink was listed: %#v", listing.Entries)
	}
	if _, err = Browse(link, Options{IncludeDirectories: true, Roots: []string{root}}); !errors.Is(err, ErrOutsideRoots) {
		t.Fatalf("symlink browse error = %v", err)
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
