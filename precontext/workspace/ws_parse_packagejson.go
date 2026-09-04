package workspace

import "encoding/json"

// ParsePackageJSONWorkspaces parses a root package.json and extracts workspace
// member patterns. Supports both the array form "workspaces": ["packages/*"]
// and Yarn's object form "workspaces": { "packages": ["packages/*"] }.
// Returns nil when no workspaces key is declared, indicating the directory
// is not a workspace root.
func ParsePackageJSONWorkspaces(source []byte) []string {
	if len(source) == 0 {
		return nil
	}
	// The workspaces field has two possible shapes: a string array, or an object
	// containing a packages array. We first parse into a raw message, then try
	// each shape in turn, ignoring unrelated nohoist configuration.
	var manifest struct {
		Workspaces json.RawMessage `json:"workspaces"`
	}
	if err := json.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	if len(manifest.Workspaces) == 0 {
		return nil
	}
	// Array form.
	var asArray []string
	if err := json.Unmarshal(manifest.Workspaces, &asArray); err == nil {
		return cleanPatterns(asArray)
	}
	// Object form.
	var asObject struct {
		Packages []string `json:"packages"`
	}
	if err := json.Unmarshal(manifest.Workspaces, &asObject); err == nil {
		return cleanPatterns(asObject.Packages)
	}
	return nil
}
