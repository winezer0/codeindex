package workspace

import "github.com/pelletier/go-toml/v2"

// ParseCargoWorkspace parses a Cargo.toml file and extracts the member and
// exclude rules under the [workspace] table. A Cargo file may be a pure
// workspace root, a regular package, or both; this method only reads
// [workspace]-related configuration. Returns two empty slices when no
// [workspace] table exists, indicating the directory is not a workspace root.
func ParseCargoWorkspace(source []byte) (members, exclude []string) {
	if len(source) == 0 {
		return nil, nil
	}
	var manifest struct {
		Workspace *struct {
			Members []string `toml:"members"`
			Exclude []string `toml:"exclude"`
		} `toml:"workspace"`
	}
	if err := toml.Unmarshal(source, &manifest); err != nil {
		return nil, nil
	}
	if manifest.Workspace == nil {
		return nil, nil
	}
	return cleanPatterns(manifest.Workspace.Members), cleanPatterns(manifest.Workspace.Exclude)
}
