package projecthttp

import (
	"os"
)

// databaseSize reads the file associated with the captured project connection.
func databaseSize(dbPath string) (int64, bool) {
	if dbPath == "" {
		return 0, false
	}
	info, err := os.Stat(dbPath)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}
	return info.Size(), true
}
