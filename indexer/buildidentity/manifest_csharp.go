package buildidentity

import (
	"encoding/xml"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// selectCSharpProject uses explicit compile items to disambiguate colocated projects.
func selectCSharpProject(paths []string, request Request, readFile func(string) ([]byte, error)) ([]string, error) {
	relFile := projectRelativeFile(request)
	matches := make([]string, 0, 1)
	for _, path := range paths {
		data, readErr := readFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("%w: read %q: %v", ErrManifestInvalid, path, readErr)
		}
		included, parseErr := csharpExplicitlyIncludes(data, relFile)
		if parseErr != nil {
			return nil, parseErr
		}
		if included {
			matches = append(matches, path)
		}
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("%w: project=%q source=%q", ErrManifestAmbiguous, request.ProjectRoot, request.FilePath)
	}
	return matches, nil
}

func csharpExplicitlyIncludes(data []byte, relFile string) (bool, error) {
	var project struct {
		Items []struct {
			Condition string `xml:"Condition,attr"`
			Compile   []struct {
				Include   string `xml:"Include,attr"`
				Remove    string `xml:"Remove,attr"`
				Exclude   string `xml:"Exclude,attr"`
				Condition string `xml:"Condition,attr"`
			} `xml:"Compile"`
		} `xml:"ItemGroup"`
	}
	if err := xml.Unmarshal(data, &project); err != nil {
		return false, fmt.Errorf("%w: csharp project XML: %v", ErrManifestInvalid, err)
	}
	for _, group := range project.Items {
		for _, item := range group.Compile {
			if strings.TrimSpace(group.Condition) != "" || strings.TrimSpace(item.Condition) != "" {
				continue
			}
			if csharpCompilePatternsMatch(item.Include, relFile) && !csharpCompilePatternsMatch(item.Remove, relFile) && !csharpCompilePatternsMatch(item.Exclude, relFile) {
				return true, nil
			}
		}
	}
	return false, nil
}

func csharpCompilePatternsMatch(patterns, relFile string) bool {
	for _, pattern := range strings.Split(patterns, ";") {
		if csharpCompilePatternMatches(pattern, relFile) {
			return true
		}
	}
	return false
}

func csharpCompilePatternMatches(pattern, relFile string) bool {
	pattern = filepath.ToSlash(strings.TrimSpace(pattern))
	relFile = filepath.ToSlash(strings.TrimSpace(relFile))
	if pattern == "" {
		return false
	}
	if pattern == relFile {
		return true
	}
	expression := regexp.QuoteMeta(pattern)
	expression = strings.ReplaceAll(expression, `\*\*/`, `(?:.*/)?`)
	expression = strings.ReplaceAll(expression, `\*\*`, `.*`)
	expression = strings.ReplaceAll(expression, `\*`, `[^/]*`)
	expression = strings.ReplaceAll(expression, `\?`, `[^/]`)
	matched, err := regexp.MatchString("^"+expression+"$", relFile)
	return err == nil && matched
}
