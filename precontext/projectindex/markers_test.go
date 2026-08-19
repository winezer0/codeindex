package projectindex

import "testing"

func TestProjectMarkersContainSupportedManifests(t *testing.T) {
	required := []string{"go.mod", "package.json", "Cargo.toml", "pyproject.toml", "setup.py"}
	markers := map[string]bool{}
	for _, marker := range ProjectMarkers {
		markers[marker] = true
	}
	for _, marker := range required {
		if !markers[marker] {
			t.Fatalf("ProjectMarkers missing %q", marker)
		}
	}
}
