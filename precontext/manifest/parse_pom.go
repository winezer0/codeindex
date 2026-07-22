package manifest

import (
	"encoding/xml"
	"sort"
	"strings"
)

// ParsePomXML parses a Maven project's pom.xml configuration file,
// converting each <dependency> node into a Spec struct.
// Maven uses coordinate format for dependencies: groupId:artifactId serves
// as the dependency name, with version defined in a separate child node.
// The scope attribute covers compile, test, provided, runtime, system,
// import, etc., following the unified field-mapping convention used for NPM
// and other ecosystems: compile is the default production scope and leaves
// Replace unset; all other scopes set Replace to the scope name and Indirect
// to true, enabling downstream filtering for production-only dependencies.
//
// Maven variable references in version strings (e.g. ${project.version},
// ${spring.version}) are preserved as-is. A future extension could resolve
// the <properties> section and parent POM inheritance to substitute them;
// the current version keeps logic lean, since the authoritative resolved
// version comes from lock files or mvn dependency:tree output rather than
// the raw pom.xml.
func ParsePomXML(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var manifest struct {
		Dependencies struct {
			Dependency []struct {
				GroupID    string `xml:"groupId"`
				ArtifactID string `xml:"artifactId"`
				Version    string `xml:"version"`
				Scope      string `xml:"scope"`
			} `xml:"dependency"`
		} `xml:"dependencies"`
	}
	if err := xml.Unmarshal(source, &manifest); err != nil {
		return nil
	}
	specs := make([]Spec, 0, len(manifest.Dependencies.Dependency))
	for _, d := range manifest.Dependencies.Dependency {
		if d.GroupID == "" || d.ArtifactID == "" {
			continue
		}
		scope := strings.TrimSpace(d.Scope)
		isProduction := scope == "" || scope == "compile"
		spec := Spec{
			Ecosystem: "maven",
			Path:      d.GroupID + ":" + d.ArtifactID,
			Version:   strings.TrimSpace(d.Version),
		}
		if !isProduction {
			spec.Indirect = true
			spec.Replace = scope
		}
		specs = append(specs, spec)
	}
	// Unified output order: XML parsing preserves the file's original
	// layout order; subsequent deduplication and edge-generation steps
	// sort alphabetically, making repeated runs comparable and diffs easier
	// to review.
	sort.Slice(specs, func(i, j int) bool {
		return specs[i].Path < specs[j].Path
	})
	return specs
}
