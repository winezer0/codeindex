package rule

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/winezer0/codeindex/pkg/filelock"

	"github.com/winezer0/parser/contenthash"
)

var catalogIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)
var languageDirPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

const (
	OriginBuiltin = "builtin"
	OriginUser    = "user"

	catalogLockName         = ".catalog.lock"
	catalogBusyError        = "rule catalog is busy: %w"
	catalogPathEscapesRoot  = "rule path escapes catalog root: %s"
	catalogPathSymlink      = "rule catalog path traverses symlink: %s"
	catalogPathNotDirectory = "rule catalog path parent is not a directory: %s"
	catalogTargetDirectory  = "rule catalog target is a directory: %s"
	catalogFilenameMismatch = "%s: rule filename must match ID %q.yaml"
)

// CatalogEntry describes one user-owned rule and its file revision.
type CatalogEntry struct {
	BaseRevision    string `json:"builtin_base_revision,omitempty"`
	BuiltinChanged  bool   `json:"builtin_changed,omitempty"`
	BuiltinRevision string `json:"builtin_revision,omitempty"`
	Overridden      bool   `json:"overridden,omitempty"`
	Disabled        bool   `json:"disabled,omitempty"`
	Rule            Rule   `json:"rule"`
	Origin          string `json:"origin"`
	Revision        string `json:"revision"`
}

type catalogFileEntry struct {
	CatalogEntry
	path string
}

// FileCatalog stores one user-owned rule per YAML file beneath a caller-owned root.
// Directory names organize files; Rule.Languages determines applicability.
// Embedded rules, if introduced, must be supplied by a separate catalog.
type FileCatalog struct {
	root   string
	logger *slog.Logger
	mu     sync.Mutex
}

// NewFileCatalog creates a catalog rooted at the caller-provided directory.
func NewFileCatalog(root string) *FileCatalog {
	return NewFileCatalogWithLogger(root, slog.Default())
}

// NewFileCatalogWithLogger creates a catalog that reports invalid rule files through logger.
func NewFileCatalogWithLogger(root string, logger *slog.Logger) *FileCatalog {
	if logger == nil {
		logger = slog.Default()
	}
	return &FileCatalog{root: root, logger: logger}
}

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

// List returns validated user rules and their revisions, warning and skipping invalid files.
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
	info, err := os.Stat(c.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("rule catalog path is not a directory: %s", c.root)
	}
	var files []catalogFileEntry
	byID := make(map[string]struct{})
	err = filepath.WalkDir(c.root, func(path string, entry os.DirEntry, walkErr error) error {
		if errors.Is(walkErr, os.ErrNotExist) && path == c.root {
			return nil
		}
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if strings.ToLower(filepath.Ext(path)) != ".yaml" {
			return nil
		}
		skip := func(cause error) error {
			c.logger.Warn("invalid rule file skipped", "path", path, "error", cause)
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return skip(fmt.Errorf("rule file is a symlink"))
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return skip(err)
		}
		var document RuleFile
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		decoder.KnownFields(true)
		if err := decoder.Decode(&document); err != nil {
			return skip(err)
		}
		if err := decoder.Decode(&RuleFile{}); err != io.EOF {
			return skip(fmt.Errorf("expected exactly one YAML document"))
		}
		if len(document.Rules) != 1 {
			return skip(fmt.Errorf("expected exactly one rule"))
		}
		current := document.Rules[0]
		if current.CreatedAt == "" || current.UpdatedAt == "" {
			info, err := entry.Info()
			if err != nil {
				return skip(err)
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
			return skip(err)
		}
		if err := validCatalogID(current.ID); err != nil {
			return skip(err)
		}
		if _, err := languageBucket(current.Languages); err != nil {
			return skip(err)
		}
		if filepath.Base(path) != current.ID+".yaml" {
			return skip(fmt.Errorf(catalogFilenameMismatch, path, current.ID))
		}
		if _, exists := byID[current.ID]; exists {
			return skip(fmt.Errorf("duplicate rule ID %q", current.ID))
		}
		byID[current.ID] = struct{}{}
		files = append(files, catalogFileEntry{CatalogEntry: CatalogEntry{Rule: current, Origin: OriginUser, Revision: digest(data), BaseRevision: document.BuiltinRevision}, path: path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Rule.Name < files[j].Rule.Name })
	return files, nil
}

// Save creates a rule in its default language bucket or updates it in place.
func (c *FileCatalog) Save(current Rule, revision string) (CatalogEntry, error) {
	return c.SaveWithBuiltinRevision(current, revision, "")
}

// SaveWithBuiltinRevision records the original definition reviewed for a user replacement.
func (c *FileCatalog) SaveWithBuiltinRevision(current Rule, revision, baseline string) (saved CatalogEntry, err error) {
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
	guard, err := c.lockDirectory()
	if err != nil {
		return CatalogEntry{}, err
	}
	defer func() { err = errors.Join(err, guard.Close()) }()
	files, err := c.filesLocked()
	if err != nil {
		return CatalogEntry{}, err
	}
	var previous *catalogFileEntry
	for i := range files {
		if files[i].Rule.ID == current.ID {
			previous = &files[i]
		}
	}
	relativeTarget := filepath.Join(bucket, current.ID+".yaml")
	oldRevision := ""
	if previous != nil {
		oldRevision = previous.Revision
		relativeTarget, err = filepath.Rel(c.root, previous.path)
		if err != nil {
			return CatalogEntry{}, err
		}
		if baseline == "" {
			baseline = previous.BaseRevision
		}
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
	target, err := safeCatalogFilePath(c.root, relativeTarget)
	if err != nil {
		return CatalogEntry{}, err
	}
	if previous == nil {
		if _, err := os.Lstat(target); err == nil {
			return CatalogEntry{}, fmt.Errorf("rule file already exists: %s", target)
		} else if !errors.Is(err, os.ErrNotExist) {
			return CatalogEntry{}, err
		}
	}
	data, err := yaml.Marshal(RuleFile{Rules: []Rule{current}, BuiltinRevision: baseline})
	if err != nil {
		return CatalogEntry{}, err
	}
	if err := writeRuleFile(target, data); err != nil {
		return CatalogEntry{}, err
	}
	return CatalogEntry{Rule: current, Origin: OriginUser, Revision: digest(data), BaseRevision: baseline}, nil
}

// safeCatalogFilePath validates a root-relative file path and creates safe parent directories.
func safeCatalogFilePath(root, relative string) (string, error) {
	if filepath.IsAbs(relative) {
		return "", fmt.Errorf(catalogPathEscapesRoot, relative)
	}
	cleanRelative := filepath.Clean(relative)
	if cleanRelative == "." || pathEscapesRoot(cleanRelative) {
		return "", fmt.Errorf(catalogPathEscapesRoot, relative)
	}
	rootPath, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	targetPath := filepath.Join(rootPath, cleanRelative)
	rootRelative, err := filepath.Rel(rootPath, targetPath)
	if err != nil {
		return "", err
	}
	if rootRelative == "." || pathEscapesRoot(rootRelative) {
		return "", fmt.Errorf(catalogPathEscapesRoot, relative)
	}
	if err := ensureCatalogDirectory(rootPath, filepath.Dir(rootRelative)); err != nil {
		return "", err
	}
	if info, err := os.Lstat(targetPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf(catalogPathSymlink, targetPath)
		}
		if info.IsDir() {
			return "", fmt.Errorf(catalogTargetDirectory, targetPath)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return filepath.Join(root, cleanRelative), nil
}

// ensureCatalogDirectory creates each missing directory without following symlinks.
func ensureCatalogDirectory(root, relative string) error {
	cleanRelative := filepath.Clean(relative)
	if cleanRelative == "." {
		return nil
	}
	if filepath.IsAbs(cleanRelative) || pathEscapesRoot(cleanRelative) {
		return fmt.Errorf(catalogPathEscapesRoot, relative)
	}
	current := root
	for _, part := range strings.Split(cleanRelative, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return fmt.Errorf(catalogPathEscapesRoot, relative)
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			info, err = os.Lstat(current)
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf(catalogPathSymlink, current)
		}
		if !info.IsDir() {
			return fmt.Errorf(catalogPathNotDirectory, current)
		}
	}
	return nil
}

// pathEscapesRoot reports whether a cleaned relative path points above its root.
func pathEscapesRoot(path string) bool {
	return path == ".." || strings.HasPrefix(path, ".."+string(filepath.Separator))
}

// Delete removes one user-owned rule file after checking its revision.
func (c *FileCatalog) Delete(id, revision string) (err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := validCatalogID(id); err != nil {
		return err
	}
	guard, err := c.lockDirectory()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, guard.Close()) }()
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

// lockDirectory coordinates optimistic writes across catalog instances and processes.
func (c *FileCatalog) lockDirectory() (*filelock.Lock, error) {
	if err := os.MkdirAll(c.root, 0755); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(c.root, catalogLockName)
	if info, err := os.Lstat(lockPath); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf(catalogPathSymlink, lockPath)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	lock, err := filelock.Acquire(lockPath)
	if err != nil {
		return nil, fmt.Errorf(catalogBusyError, err)
	}
	return lock, nil
}

func writeRuleFile(path string, data []byte) error {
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
	return renameRuleFile(temp.Name(), path)
}

const (
	ruleFileRenameAttempts  = 10
	ruleFileRenameDelay     = 25 * time.Millisecond
	windowsAccessDenied     = syscall.Errno(5)
	windowsSharingViolation = syscall.Errno(32)
	windowsLockViolation    = syscall.Errno(33)
)

func renameRuleFile(source, destination string) error {
	if runtime.GOOS != "windows" {
		return os.Rename(source, destination)
	}
	return retryWindowsFileOperation(func() error { return os.Rename(source, destination) }, time.Sleep)
}

// retryWindowsFileOperation absorbs short-lived Windows file locks while keeping
// permanent rename failures immediate and bounded.
func retryWindowsFileOperation(operation func() error, wait func(time.Duration)) error {
	for attempt := 1; ; attempt++ {
		err := operation()
		if err == nil || attempt >= ruleFileRenameAttempts ||
			(!errors.Is(err, windowsAccessDenied) && !errors.Is(err, windowsSharingViolation) && !errors.Is(err, windowsLockViolation)) {
			return err
		}
		wait(time.Duration(attempt) * ruleFileRenameDelay)
	}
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
	return contenthash.FullHex(data)
}
