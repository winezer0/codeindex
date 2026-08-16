package manifest

import (
	"encoding/json"
	"sort"
)

// ParseComposerJSON parses Composer production and development dependencies.
func ParseComposerJSON(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var data struct {
		Require    map[string]string `json:"require"`
		RequireDev map[string]string `json:"require-dev"`
	}
	if err := json.Unmarshal(source, &data); err != nil {
		return nil
	}
	result := append(composerBlock(data.Require, ""), composerBlock(data.RequireDev, "dev")...)
	sort.Slice(result, func(i, j int) bool {
		if result[i].Path != result[j].Path {
			return result[i].Path < result[j].Path
		}
		return result[i].Replace < result[j].Replace
	})
	return result
}

func composerBlock(dependencies map[string]string, kind string) []Spec {
	result := make([]Spec, 0, len(dependencies))
	for path, version := range dependencies {
		if path == "php" || len(path) >= 4 && path[:4] == "ext-" {
			continue
		}
		result = append(result, Spec{Ecosystem: "composer", Path: path, Version: version, Indirect: kind != "", Replace: kind})
	}
	return result
}
