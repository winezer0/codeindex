package moduleindex

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/winezer0/parser/basetypes"
)

const (
	EcosystemCargo    = "cargo"
	rustTargetLib     = "lib"
	rustTargetBin     = "bin"
	rustTargetExample = "example"
	rustTargetTest    = "test"
	rustTargetBench   = "bench"
	rustTargetBuild   = "build-script"
)

type cargoPackageTargets struct {
	Name         string `toml:"name"`
	Edition      string `toml:"edition"`
	Build        any    `toml:"build"`
	Autolib      *bool  `toml:"autolib"`
	Autobins     *bool  `toml:"autobins"`
	Autoexamples *bool  `toml:"autoexamples"`
	Autotests    *bool  `toml:"autotests"`
	Autobenches  *bool  `toml:"autobenches"`
}

type cargoTargetSpec struct {
	Name string `toml:"name"`
	Path string `toml:"path"`
}

type cargoTargetManifest struct {
	Package  *cargoPackageTargets `toml:"package"`
	Library  *cargoTargetSpec     `toml:"lib"`
	Binaries []cargoTargetSpec    `toml:"bin"`
	Examples []cargoTargetSpec    `toml:"example"`
	Tests    []cargoTargetSpec    `toml:"test"`
	Benches  []cargoTargetSpec    `toml:"bench"`
}

type rustCrateTargetIndex struct {
	moduleRoot  string
	exact       map[string][]basetypes.RustCrateTarget
	directories map[string][]basetypes.RustCrateTarget
}

// RustTargetForPath resolves one source file to its Cargo target when ownership is provable.
func (module Module) RustTargetForPath(relPath string) (basetypes.RustCrateTarget, basetypes.RustCrateTargetState) {
	if module.Ecosystem != EcosystemCargo {
		return basetypes.RustCrateTarget{}, ""
	}
	if module.rustTargetIndex == nil {
		return basetypes.RustCrateTarget{}, basetypes.RustCrateTargetUnknown
	}
	return module.rustTargetIndex.resolve(relPath)
}

func scanRustCrateTargets(root string, source []byte) ([]basetypes.RustCrateTarget, string, string, error) {
	var manifest cargoTargetManifest
	if err := toml.Unmarshal(source, &manifest); err != nil {
		return nil, "", "", fmt.Errorf("decode Cargo target metadata: %w", err)
	}
	if manifest.Package == nil || strings.TrimSpace(manifest.Package.Name) == "" {
		return nil, "", "", nil
	}
	packageName := strings.TrimSpace(manifest.Package.Name)
	targets := make([]basetypes.RustCrateTarget, 0, len(manifest.Binaries)+len(manifest.Examples)+len(manifest.Tests)+len(manifest.Benches)+2)
	seen := make(map[string]bool)
	add := func(kind, name, targetPath string) {
		name = strings.TrimSpace(name)
		targetPath = cleanCargoTargetPath(targetPath)
		if targetPath == "" {
			return
		}
		if name == "" {
			name = cargoTargetName(kind, targetPath, packageName)
		}
		crateName := normalizeRustCrateName(name)
		if crateName == "" {
			return
		}
		key := kind + "\x00" + targetPath
		if seen[key] {
			return
		}
		seen[key] = true
		identity := strings.Join([]string{kind, crateName, targetPath}, "\x00")
		targets = append(targets, basetypes.RustCrateTarget{
			Identity: identity, CrateName: crateName, Kind: kind, RootPath: targetPath,
		})
	}

	if manifest.Library != nil {
		name := manifest.Library.Name
		if strings.TrimSpace(name) == "" {
			name = packageName
		}
		rootPath := manifest.Library.Path
		if strings.TrimSpace(rootPath) == "" {
			rootPath = "src/lib.rs"
		}
		add(rustTargetLib, name, rootPath)
	}

	for _, target := range manifest.Binaries {
		addExplicitCargoTarget(add, rustTargetBin, target, packageName)
	}
	for _, target := range manifest.Examples {
		addExplicitCargoTarget(add, rustTargetExample, target, packageName)
	}
	for _, target := range manifest.Tests {
		addExplicitCargoTarget(add, rustTargetTest, target, packageName)
	}
	for _, target := range manifest.Benches {
		addExplicitCargoTarget(add, rustTargetBench, target, packageName)
	}

	autoDiscoveryDefault := true
	edition := strings.TrimSpace(manifest.Package.Edition)
	if edition == "" {
		edition = "2015"
	}
	if edition == "2015" && hasExplicitCargoTargets(manifest) {
		autoDiscoveryDefault = false
	}
	if boolValue(manifest.Package.Autolib, autoDiscoveryDefault) && manifest.Library == nil && fileExists(root, "src/lib.rs") {
		add(rustTargetLib, packageName, "src/lib.rs")
	}
	if boolValue(manifest.Package.Autobins, autoDiscoveryDefault) {
		if fileExists(root, "src/main.rs") {
			add(rustTargetBin, packageName, "src/main.rs")
		}
		if err := addAutoCargoTargets(root, add, rustTargetBin, "src/bin"); err != nil {
			return nil, "", "", err
		}
	}
	for _, auto := range []struct {
		enabled *bool
		kind    string
		dir     string
	}{
		{manifest.Package.Autoexamples, rustTargetExample, "examples"},
		{manifest.Package.Autotests, rustTargetTest, "tests"},
		{manifest.Package.Autobenches, rustTargetBench, "benches"},
	} {
		if boolValue(auto.enabled, autoDiscoveryDefault) {
			if err := addAutoCargoTargets(root, add, auto.kind, auto.dir); err != nil {
				return nil, "", "", err
			}
		}
	}
	if buildPath, enabled := cargoBuildScriptPath(root, manifest.Package.Build); enabled {
		add(rustTargetBuild, "build_script", buildPath)
	}

	sort.Slice(targets, func(i, j int) bool {
		left, right := targets[i], targets[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.RootPath != right.RootPath {
			return left.RootPath < right.RootPath
		}
		return left.CrateName < right.CrateName
	})
	for _, target := range targets {
		if target.Kind == rustTargetLib {
			return targets, target.CrateName, target.Identity, nil
		}
	}
	return targets, "", "", nil
}

func hasExplicitCargoTargets(manifest cargoTargetManifest) bool {
	return manifest.Library != nil || len(manifest.Binaries) > 0 || len(manifest.Examples) > 0 || len(manifest.Tests) > 0 || len(manifest.Benches) > 0
}

func cargoBuildScriptPath(root string, setting any) (string, bool) {
	switch value := setting.(type) {
	case string:
		return cleanCargoTargetPath(value), true
	case bool:
		if !value {
			return "", false
		}
	}
	if fileExists(root, "build.rs") {
		return "build.rs", true
	}
	return "", false
}

func addExplicitCargoTarget(add func(string, string, string), kind string, spec cargoTargetSpec, packageName string) {
	name := strings.TrimSpace(spec.Name)
	rootPath := strings.TrimSpace(spec.Path)
	if name == "" && rootPath != "" {
		name = cargoTargetName(kind, rootPath, packageName)
	}
	if name == "" {
		name = packageName
	}
	if rootPath == "" {
		rootPath = defaultCargoTargetPath(kind, name, packageName)
	}
	add(kind, name, rootPath)
}

func addAutoCargoTargets(root string, add func(string, string, string), kind, directory string) error {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read Cargo target directory %s: %w", directory, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			mainPath := path.Join(directory, entry.Name(), "main.rs")
			if fileExists(root, mainPath) {
				add(kind, entry.Name(), mainPath)
			}
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".rs") {
			rootPath := path.Join(directory, entry.Name())
			add(kind, cargoTargetName(kind, rootPath, ""), rootPath)
		}
	}
	return nil
}

func defaultCargoTargetPath(kind, name, packageName string) string {
	if kind == rustTargetBin && name == packageName {
		return "src/main.rs"
	}
	directory := map[string]string{
		rustTargetBin: "src/bin", rustTargetExample: "examples",
		rustTargetTest: "tests", rustTargetBench: "benches",
	}[kind]
	if directory == "" {
		return ""
	}
	return path.Join(directory, name+".rs")
}

func cargoTargetName(kind, targetPath, packageName string) string {
	base := path.Base(cleanCargoTargetPath(targetPath))
	if base == "main.rs" {
		if kind == rustTargetBin && path.Dir(targetPath) == "src" {
			return packageName
		}
		return path.Base(path.Dir(targetPath))
	}
	return strings.TrimSuffix(base, path.Ext(base))
}

func normalizeRustCrateName(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "-", "_")
}

func cleanCargoTargetPath(value string) string {
	value = strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	if value == "" || path.IsAbs(value) {
		return ""
	}
	cleaned := path.Clean(value)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return ""
	}
	return strings.TrimPrefix(cleaned, "./")
}

func fileExists(root, relPath string) bool {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(relPath)))
	return err == nil && !info.IsDir()
}

func boolValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func newRustCrateTargetIndex(moduleRoot string, targets []basetypes.RustCrateTarget) *rustCrateTargetIndex {
	index := &rustCrateTargetIndex{
		moduleRoot: normalizeRel(moduleRoot), exact: make(map[string][]basetypes.RustCrateTarget),
		directories: make(map[string][]basetypes.RustCrateTarget),
	}
	for _, target := range targets {
		rootPath := cleanCargoTargetPath(target.RootPath)
		index.exact[rootPath] = append(index.exact[rootPath], target)
		index.directories[path.Dir(rootPath)] = append(index.directories[path.Dir(rootPath)], target)
	}
	return index
}

func (index *rustCrateTargetIndex) resolve(relPath string) (basetypes.RustCrateTarget, basetypes.RustCrateTargetState) {
	if index == nil {
		return basetypes.RustCrateTarget{}, basetypes.RustCrateTargetUnknown
	}
	filePath := normalizeRel(relPath)
	if index.moduleRoot != "" && index.moduleRoot != "." {
		filePath = strings.TrimPrefix(filePath, index.moduleRoot+"/")
	}
	if candidates := index.exact[filePath]; len(candidates) > 0 {
		return uniqueRustTarget(candidates)
	}
	for directory := path.Dir(filePath); directory != "." && directory != "/"; directory = path.Dir(directory) {
		if candidates := index.directories[directory]; len(candidates) > 0 {
			return uniqueRustTarget(candidates)
		}
	}
	return basetypes.RustCrateTarget{}, basetypes.RustCrateTargetUnknown
}

func uniqueRustTarget(candidates []basetypes.RustCrateTarget) (basetypes.RustCrateTarget, basetypes.RustCrateTargetState) {
	if len(candidates) == 0 {
		return basetypes.RustCrateTarget{}, basetypes.RustCrateTargetUnknown
	}
	first := candidates[0]
	for _, candidate := range candidates[1:] {
		if candidate.Identity != first.Identity {
			return basetypes.RustCrateTarget{}, basetypes.RustCrateTargetAmbiguous
		}
	}
	return first, basetypes.RustCrateTargetResolved
}
