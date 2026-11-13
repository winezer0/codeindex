// Package filebrowser provides metadata-only access for server-side path pickers.
package filebrowser

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// EntryKind describes a selectable filesystem entry.
type EntryKind string

// LocationKind identifies a navigation starting point.
type LocationKind string

const (
	// EntryDirectory identifies a directory entry.
	EntryDirectory EntryKind = "directory"
	// EntryFile identifies an allowed regular file entry.
	EntryFile EntryKind = "file"
	// LocationHome identifies the user's home directory.
	LocationHome LocationKind = "home"
	// LocationVolume identifies a filesystem root.
	LocationVolume LocationKind = "volume"
)

var (
	// ErrNotDirectory reports that a browse target is not a directory.
	ErrNotDirectory = errors.New("file browser path is not a directory")
	// ErrInvalidOptions reports that a browse request has no selectable entry type.
	ErrInvalidOptions = errors.New("file browser options have no selectable entries")
)

// Options controls which entries appear in a directory listing.
type Options struct {
	IncludeDirectories bool
	IncludeFiles       bool
	AllowedFileNames   []string
}

// Entry describes one selectable filesystem entry without exposing its contents.
type Entry struct {
	Name string    `json:"name"`
	Path string    `json:"path"`
	Kind EntryKind `json:"kind"`
}

// Location describes a starting point offered when no directory is open.
type Location struct {
	Kind LocationKind `json:"kind"`
	Path string       `json:"path"`
}

// Listing contains one directory or the platform's initial navigation locations.
type Listing struct {
	Path      string     `json:"path,omitempty"`
	Parent    string     `json:"parent,omitempty"`
	Locations []Location `json:"locations,omitempty"`
	Entries   []Entry    `json:"entries"`
}

// Browse lists directories and explicitly allowed regular files in path.
func Browse(path string, options Options) (Listing, error) {
	if !options.IncludeDirectories && !options.IncludeFiles && len(options.AllowedFileNames) == 0 {
		return Listing{}, ErrInvalidOptions
	}
	if path == "" {
		locations, err := InitialLocations()
		return Listing{Locations: locations, Entries: []Entry{}}, err
	}
	return browseDirectory(path, options)
}

// InitialLocations returns the home directory and mounted filesystem roots.
func InitialLocations() ([]Location, error) {
	roots, err := systemRoots()
	if err != nil {
		return nil, err
	}
	locations := make([]Location, 0, len(roots)+1)
	if home, homeErr := os.UserHomeDir(); homeErr == nil && home != "" {
		locations = append(locations, Location{Kind: LocationHome, Path: filepath.Clean(home)})
	}
	locations = append(locations, roots...)
	return uniqueLocations(locations), nil
}

func browseDirectory(path string, options Options) (Listing, error) {
	absPath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return Listing{}, fmt.Errorf("resolve browser path: %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return Listing{}, fmt.Errorf("inspect browser path: %w", err)
	}
	if !info.IsDir() {
		return Listing{}, ErrNotDirectory
	}
	items, err := os.ReadDir(absPath)
	if err != nil {
		return Listing{}, fmt.Errorf("read browser path: %w", err)
	}
	allowed := allowedNames(options.AllowedFileNames)
	entries := make([]Entry, 0, len(items))
	for _, item := range items {
		entry, include := makeEntry(absPath, item, options.IncludeDirectories, options.IncludeFiles, allowed)
		if include {
			entries = append(entries, entry)
		}
	}
	sortEntries(entries)
	parent := filepath.Dir(absPath)
	if parent == absPath {
		parent = ""
	}
	return Listing{Path: absPath, Parent: parent, Entries: entries}, nil
}

func allowedNames(values []string) map[string]struct{} {
	allowed := make(map[string]struct{}, len(values))
	for _, value := range values {
		allowed[strings.ToLower(filepath.Base(value))] = struct{}{}
	}
	return allowed
}

func makeEntry(directory string, item fs.DirEntry, includeDirectories, includeFiles bool, allowed map[string]struct{}) (Entry, bool) {
	path := filepath.Join(directory, item.Name())
	info, err := item.Info()
	if err != nil {
		return Entry{}, false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		info, err = os.Stat(path)
		if err != nil {
			return Entry{}, false
		}
	}
	if info.IsDir() && includeDirectories {
		return Entry{Name: item.Name(), Path: path, Kind: EntryDirectory}, true
	}
	if !info.Mode().IsRegular() {
		return Entry{}, false
	}
	if includeFiles {
		return Entry{Name: item.Name(), Path: path, Kind: EntryFile}, true
	}
	if _, ok := allowed[strings.ToLower(item.Name())]; !ok {
		return Entry{}, false
	}
	return Entry{Name: item.Name(), Path: path, Kind: EntryFile}, true
}

func sortEntries(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Kind != entries[j].Kind {
			return entries[i].Kind == EntryDirectory
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
}

func uniqueLocations(locations []Location) []Location {
	seen := make(map[string]struct{}, len(locations))
	result := make([]Location, 0, len(locations))
	for _, location := range locations {
		path := filepath.Clean(location.Path)
		key := path
		if filepath.Separator == '\\' {
			key = strings.ToLower(path)
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		location.Path = path
		result = append(result, location)
	}
	return result
}
