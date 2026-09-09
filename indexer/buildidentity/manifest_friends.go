package buildidentity

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func resolveKotlinFriends(request Request, compilationID string, readFile func(string) ([]byte, error)) ([]string, error) {
	if !strings.EqualFold(request.Language, "kotlin") || compilationID == "" {
		return nil, nil
	}
	paths := make([]string, 0, 2)
	for _, name := range []string{"build.gradle.kts", "build.gradle"} {
		path := filepath.Join(request.ProjectRoot, name)
		if _, err := os.Stat(path); err == nil {
			paths = append(paths, path)
		}
	}
	if len(paths) != 1 {
		return nil, nil
	}
	data, err := readFile(paths[0])
	if err != nil {
		return nil, fmt.Errorf("%w: read %q: %v", ErrManifestInvalid, paths[0], err)
	}
	current, err := kotlinSourceSetFromManifest(request, data)
	if err != nil {
		return nil, err
	}
	if current == "" {
		return nil, nil
	}
	base := strings.TrimSuffix(compilationID, ":"+current)
	pairs := kotlinAssociateWithPairs(data)
	identities := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		if pair[1] == current {
			identities = append(identities, base+":"+pair[0])
		}
	}
	return identities, nil
}

func kotlinAssociateWithPairs(data []byte) [][2]string {
	data = stripGradleComments(data)
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?m)\b([A-Za-z][A-Za-z0-9_]*)\.associateWith\s*\(\s*([A-Za-z][A-Za-z0-9_]*)\s*\)`),
		regexp.MustCompile(`(?s)getByName\s*\(\s*["']([^"']+)["']\s*\).*?associateWith\s*\(\s*getByName\s*\(\s*["']([^"']+)["']\s*\)\s*\)`),
	}
	var pairs [][2]string
	for _, pattern := range patterns {
		for _, match := range pattern.FindAllSubmatch(data, -1) {
			if len(match) == 3 {
				pairs = append(pairs, [2]string{string(match[1]), string(match[2])})
			}
		}
	}
	return pairs
}

func resolveCSharpFriends(request Request, readFile func(string) ([]byte, error)) ([]string, error) {
	if !strings.EqualFold(request.Language, "csharp") || request.RepositoryRoot == "" {
		return nil, nil
	}
	paths, err := filepath.Glob(filepath.Join(request.ProjectRoot, "*.csproj"))
	if err != nil {
		return nil, fmt.Errorf("%w: scan csharp friends: %v", ErrManifestInvalid, err)
	}
	if len(paths) > 1 {
		paths, err = selectCSharpProject(paths, request, readFile)
		if err != nil {
			return nil, err
		}
	}
	if len(paths) != 1 {
		return nil, nil
	}
	data, err := readFile(paths[0])
	if err != nil {
		return nil, fmt.Errorf("%w: read %q: %v", ErrManifestInvalid, paths[0], err)
	}
	names, err := parseInternalsVisibleTo(data)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	return resolveAssemblyNames(request, names, readFile)
}

func parseInternalsVisibleTo(data []byte) ([]string, error) {
	var project struct {
		Items []struct {
			Friends []struct {
				Include string `xml:"Include,attr"`
			} `xml:"InternalsVisibleTo"`
		} `xml:"ItemGroup"`
	}
	if err := xml.Unmarshal(data, &project); err != nil {
		return nil, fmt.Errorf("%w: csharp project XML: %v", ErrManifestInvalid, err)
	}
	var names []string
	for _, group := range project.Items {
		for _, friend := range group.Friends {
			name := strings.TrimSpace(strings.Split(friend.Include, ",")[0])
			if name != "" {
				names = append(names, name)
			}
		}
	}
	return names, nil
}

func resolveAssemblyNames(request Request, names []string, readFile func(string) ([]byte, error)) ([]string, error) {
	wanted := make(map[string]struct{}, len(names))
	for _, name := range names {
		wanted[name] = struct{}{}
	}
	resolved := make(map[string]string, len(names))
	invalidProjects := 0
	err := filepath.WalkDir(request.RepositoryRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			invalidProjects++
			return nil
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".csproj") {
			return nil
		}
		data, readErr := readFile(path)
		if readErr != nil {
			invalidProjects++
			return nil
		}
		name, parseErr := parseAssemblyName(data)
		if parseErr != nil {
			invalidProjects++
			return nil
		}
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		}
		if _, ok := wanted[name]; !ok {
			return nil
		}
		projectID, projectErr := filepath.Rel(request.RepositoryRoot, filepath.Dir(path))
		if projectErr != nil {
			return nil
		}
		identity, buildErr := BuildAssemblyID(Request{WorkspaceID: request.WorkspaceID, RepoPrefix: request.RepoPrefix, ProjectID: filepath.ToSlash(projectID)}, name)
		if buildErr != nil {
			return buildErr
		}
		if previous, exists := resolved[name]; exists && previous != identity {
			return fmt.Errorf("%w: friend assembly=%q", ErrManifestAmbiguous, name)
		}
		resolved[name] = identity
		return nil
	})
	if err != nil {
		return nil, err
	}
	for name := range wanted {
		if resolved[name] != "" {
			continue
		}
		if invalidProjects > 0 {
			return nil, fmt.Errorf("%w: friend assembly=%q could not be resolved because %d project manifest(s) were unreadable", ErrManifestInvalid, name, invalidProjects)
		}
		return nil, fmt.Errorf("%w: friend assembly=%q was not found", ErrManifestUnavailable, name)
	}
	identities := make([]string, 0, len(resolved))
	for _, name := range names {
		if identity := resolved[name]; identity != "" {
			identities = append(identities, identity)
		}
	}
	return identities, nil
}
