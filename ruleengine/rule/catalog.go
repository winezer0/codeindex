package rule

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

var catalogIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)
var languageDirPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// CatalogEntry describes one user-owned rule and its file revision.
type CatalogEntry struct {
	Rule     Rule   `json:"rule"`
	Origin   string `json:"origin"`
	Revision string `json:"revision"`
}

type catalogFileEntry struct {
	CatalogEntry
	path string
}

// FileCatalog stores one user rule per YAML file under a language bucket.
// Embedded rules, if introduced, must be supplied by a separate catalog.
type FileCatalog struct {
	root string
	mu   sync.Mutex
}

// NewFileCatalog creates a catalog rooted at the caller-provided directory.
func NewFileCatalog(root string) *FileCatalog { return &FileCatalog{root: root} }

// Load returns user rules for scan engines.
func (c *FileCatalog) Load() (*RuleSet, error) {
	entries, err := c.List()
	if err != nil {
		return nil, err
	}
	result := &RuleSet{Rules: make([]Rule, 0, len(entries))}
	for _, entry := range entries {
		result.Rules = append(result.Rules, entry.Rule)
	}
	return result, nil
}

// List returns validated user rules and their revisions.
func (c *FileCatalog) List() ([]CatalogEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	files, err := c.filesLocked()
	if err != nil {
		return nil, err
	}
	entries := make([]CatalogEntry, 0, len(files))
	for _, file := range files {
		entries = append(entries, file.CatalogEntry)
	}
	return entries, nil
}

func (c *FileCatalog) filesLocked() ([]catalogFileEntry, error) {
	var files []catalogFileEntry
	byID := make(map[string]struct{})
	byName := make(map[string]string)
	err := filepath.WalkDir(c.root, func(path string, entry os.DirEntry, walkErr error) error {
		if errors.Is(walkErr, os.ErrNotExist) && path == c.root {
			return nil
		}
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("rule file %s is a symlink", path)
		}
		if strings.ToLower(filepath.Ext(path)) != ".yaml" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var document RuleFile
		if err := yaml.Unmarshal(data, &document); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if len(document.Rules) != 1 {
			return fmt.Errorf("%s: expected exactly one rule", path)
		}
		current := document.Rules[0]
		if current.CreatedAt == "" || current.UpdatedAt == "" {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			fallback := info.ModTime().UTC().Format(time.RFC3339)
			if current.CreatedAt == "" {
				current.CreatedAt = fallback
			}
			if current.UpdatedAt == "" {
				current.UpdatedAt = fallback
			}
		}
		if err := current.Validate(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := validCatalogID(current.ID); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		bucket, err := languageBucket(current.Languages)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if filepath.Clean(path) != filepath.Clean(filepath.Join(c.root, bucket, current.ID+".yaml")) {
			return fmt.Errorf("%s: rule must be stored under %s/%s.yaml", path, bucket, current.ID)
		}
		if _, exists := byID[current.ID]; exists {
			return fmt.Errorf("duplicate rule ID %q", current.ID)
		}
		byID[current.ID] = struct{}{}
		name := strings.ToLower(strings.TrimSpace(current.Name))
		if other, exists := byName[name]; exists {
			return fmt.Errorf("rules %q and %q have the same name", current.ID, other)
		}
		byName[name] = current.ID
		files = append(files, catalogFileEntry{CatalogEntry: CatalogEntry{Rule: current, Origin: "user", Revision: digest(data)}, path: path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Rule.Name < files[j].Rule.Name })
	return files, nil
}

// Save creates or replaces one user rule, moving it when its language bucket changes.
func (c *FileCatalog) Save(current Rule, revision string) (CatalogEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if current.ID == "" {
		bytes := make([]byte, 16)
		if _, err := rand.Read(bytes); err != nil {
			return CatalogEntry{}, err
		}
		current.ID = hex.EncodeToString(bytes)
	}
	if err := validCatalogID(current.ID); err != nil {
		return CatalogEntry{}, err
	}
	if err := current.Validate(); err != nil {
		return CatalogEntry{}, err
	}
	bucket, err := languageBucket(current.Languages)
	if err != nil {
		return CatalogEntry{}, err
	}
	files, err := c.filesLocked()
	if err != nil {
		return CatalogEntry{}, err
	}
	var previous *catalogFileEntry
	for i := range files {
		if files[i].Rule.ID == current.ID {
			previous = &files[i]
		}
		if files[i].Rule.ID != current.ID && strings.EqualFold(files[i].Rule.Name, current.Name) {
			return CatalogEntry{}, fmt.Errorf("rule name %q already exists", current.Name)
		}
	}
	oldPath := ""
	oldRevision := ""
	if previous != nil {
		oldPath, oldRevision = previous.path, previous.Revision
	}
	if oldRevision != revision {
		return CatalogEntry{}, fmt.Errorf("rule revision conflict")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if previous == nil {
		current.CreatedAt = now
	} else {
		current.CreatedAt = previous.Rule.CreatedAt
	}
	current.UpdatedAt = now
	target := filepath.Join(c.root, bucket, current.ID+".yaml")
	if oldPath != target {
		if _, err := os.Stat(target); err == nil {
			return CatalogEntry{}, fmt.Errorf("rule file already exists: %s", target)
		} else if !errors.Is(err, os.ErrNotExist) {
			return CatalogEntry{}, err
		}
	}
	data, err := yaml.Marshal(RuleFile{Rules: []Rule{current}})
	if err != nil {
		return CatalogEntry{}, err
	}
	if err := writeRuleFile(target, data); err != nil {
		return CatalogEntry{}, err
	}
	if oldPath != "" && oldPath != target {
		if err := os.Remove(oldPath); err != nil {
			_ = os.Remove(target)
			return CatalogEntry{}, err
		}
	}
	return CatalogEntry{Rule: current, Origin: "user", Revision: digest(data)}, nil
}

// Delete removes one user-owned rule file after checking its revision.
func (c *FileCatalog) Delete(id, revision string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := validCatalogID(id); err != nil {
		return err
	}
	files, err := c.filesLocked()
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Rule.ID != id {
			continue
		}
		if file.Revision != revision {
			return fmt.Errorf("rule revision conflict")
		}
		return os.Remove(file.path)
	}
	return os.ErrNotExist
}

func writeRuleFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".rule-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func languageBucket(languages []string) (string, error) {
	unique := make(map[string]struct{}, len(languages))
	for _, language := range languages {
		value := strings.ToLower(strings.TrimSpace(language))
		if !languageDirPattern.MatchString(value) {
			return "", fmt.Errorf("invalid rule language %q", language)
		}
		unique[value] = struct{}{}
	}
	if len(unique) == 0 {
		return "any", nil
	}
	if len(unique) > 1 {
		return "multi", nil
	}
	for value := range unique {
		return value, nil
	}
	return "", fmt.Errorf("invalid rule language list")
}

func validCatalogID(id string) error {
	if !catalogIDPattern.MatchString(id) {
		return fmt.Errorf("invalid rule ID %q", id)
	}
	return nil
}

func digest(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
