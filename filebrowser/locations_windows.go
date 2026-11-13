//go:build windows

package filebrowser

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func systemRoots() ([]Location, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, fmt.Errorf("list filesystem roots: %w", err)
	}
	roots := make([]Location, 0)
	for drive := uint32(0); drive < 26; drive++ {
		if mask&(1<<drive) == 0 {
			continue
		}
		path := fmt.Sprintf("%c:\\", 'A'+drive)
		roots = append(roots, Location{Kind: LocationVolume, Path: path})
	}
	return roots, nil
}
