//go:build !windows

package filebrowser

import "path/filepath"

func systemRoots() ([]Location, error) {
	return []Location{{Kind: LocationVolume, Path: string(filepath.Separator)}}, nil
}
