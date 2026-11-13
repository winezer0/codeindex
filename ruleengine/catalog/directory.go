package catalog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	// DefaultUserDirectory names the external rule directory beside the application.
	DefaultUserDirectory = "rules"
	// DirectoryExplicit identifies a caller-supplied rule directory.
	DirectoryExplicit = "explicit"
	// DirectoryExecutable identifies an existing directory beside the executable.
	DirectoryExecutable = "executable"
	// DirectoryWorking identifies an existing directory in the startup working directory.
	DirectoryWorking = "working_directory"
	// DirectoryDefault identifies the future save location when neither default exists.
	DirectoryDefault      = "default_executable"
	directoryNotDirectory = "rule directory: %s is not a directory"
	directoryInspectError = "rule directory: inspect %s: %w"
)

// UserDirectory records the absolute directory selected for one application instance.
type UserDirectory struct {
	Path   string
	Source string
}

// ResolveUserDirectory selects one external directory without creating or merging directories.
// Relative explicit paths are interpreted against the process working directory.
func ResolveUserDirectory(explicit string) (UserDirectory, error) {
	executable, err := os.Executable()
	if err != nil {
		return UserDirectory{}, err
	}
	working, err := os.Getwd()
	if err != nil {
		return UserDirectory{}, err
	}
	return resolveUserDirectory(explicit, executable, working)
}

// resolveUserDirectory keeps environment discovery separate from deterministic path selection.
func resolveUserDirectory(explicit, executable, working string) (UserDirectory, error) {
	if explicit != "" {
		if !filepath.IsAbs(explicit) {
			explicit = filepath.Join(working, explicit)
		}
		selected := UserDirectory{Path: filepath.Clean(explicit), Source: DirectoryExplicit}
		_, err := inspectUserDirectory(selected.Path)
		return selected, err
	}
	candidates := []UserDirectory{
		{Path: filepath.Join(filepath.Dir(executable), DefaultUserDirectory), Source: DirectoryExecutable},
		{Path: filepath.Join(working, DefaultUserDirectory), Source: DirectoryWorking},
	}
	for _, candidate := range candidates {
		exists, err := inspectUserDirectory(candidate.Path)
		if err != nil {
			return UserDirectory{}, err
		}
		if exists {
			return candidate, nil
		}
	}
	return UserDirectory{Path: candidates[0].Path, Source: DirectoryDefault}, nil
}

// inspectUserDirectory accepts missing directories but rejects invalid or unreadable locations.
func inspectUserDirectory(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, validateDirectoryParent(path)
	}
	if err != nil {
		return false, fmt.Errorf(directoryInspectError, path, err)
	}
	if !info.IsDir() {
		return false, fmt.Errorf(directoryNotDirectory, path)
	}
	directory, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf(directoryInspectError, path, err)
	}
	_, readErr := directory.ReadDir(1)
	if errors.Is(readErr, io.EOF) {
		readErr = nil
	}
	if err := errors.Join(readErr, directory.Close()); err != nil {
		return false, fmt.Errorf(directoryInspectError, path, err)
	}
	return true, nil
}

// validateDirectoryParent rejects missing paths underneath a file or an inaccessible ancestor.
func validateDirectoryParent(path string) error {
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		info, err := os.Stat(parent)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf(directoryNotDirectory, parent)
			}
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) || parent == filepath.Dir(parent) {
			return fmt.Errorf(directoryInspectError, parent, err)
		}
	}
}
