package rule

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func catalogTestRule(id, name string) Rule {
	return Rule{ConfirmationKind: "data", ID: id, Name: name, Description: "example", Severity: SeverityHigh, Category: "test", Mode: ModeNone, Locate: LocateCode, Sinks: []string{"secret"}}
}

func TestFileCatalogStoresAndUpdatesUserRule(t *testing.T) {
	root := t.TempDir()
	catalog := NewFileCatalog(root)
	current := catalogTestRule("example", "example")
	entry, err := catalog.Save(current, "")
	if err != nil || entry.Origin != "user" || entry.Revision == "" {
		t.Fatalf("create: %+v, %v", entry, err)
	}
	if entry.Rule.CreatedAt == "" || entry.Rule.UpdatedAt != entry.Rule.CreatedAt {
		t.Fatalf("initial timestamps: %+v", entry.Rule)
	}
	stored, err := os.ReadFile(filepath.Join(root, "any", "example.yaml"))
	if err != nil || !strings.Contains(string(stored), "created_at:") || !strings.Contains(string(stored), "updated_at:") {
		t.Fatalf("stored timestamps: %s, %v", stored, err)
	}
	createdAt := entry.Rule.CreatedAt
	for _, languages := range [][]string{{"go"}, {"go", "python"}} {
		current.Languages = languages
		entry, err = catalog.Save(current, entry.Revision)
		if err != nil {
			t.Fatal(err)
		}
		if entry.Rule.CreatedAt != createdAt || entry.Rule.UpdatedAt == "" {
			t.Fatalf("updated timestamps: %+v", entry.Rule)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "any", "example.yaml")); err != nil {
		t.Fatalf("update moved the rule from its original directory: %v", err)
	}
	for _, bucket := range []string{"go", "multi"} {
		if _, err := os.Stat(filepath.Join(root, bucket, "example.yaml")); !os.IsNotExist(err) {
			t.Fatalf("stale %s file: %v", bucket, err)
		}
	}
	loaded, err := catalog.Load()
	if err != nil || len(loaded.Rules) != 1 || len(loaded.Rules[0].Languages) != 2 {
		t.Fatalf("load: %+v, %v", loaded, err)
	}
	if _, err := catalog.Save(current, "stale"); err == nil {
		t.Fatal("expected revision conflict")
	}
	if err := catalog.Delete(current.ID, "stale"); err == nil {
		t.Fatal("expected delete revision conflict")
	}
	if err := catalog.Delete(current.ID, entry.Revision); err != nil {
		t.Fatal(err)
	}
	entries, err := catalog.List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("delete: %+v, %v", entries, err)
	}
}

func TestFileCatalogCreatesRulesInDefaultLanguageBucket(t *testing.T) {
	tests := []struct {
		name      string
		id        string
		languages []string
		bucket    string
	}{
		{name: "all languages", id: "all-languages", bucket: "any"},
		{name: "one language", id: "one-language", languages: []string{"go"}, bucket: "go"},
		{name: "multiple languages", id: "multiple-languages", languages: []string{"go", "python"}, bucket: "multi"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			current := catalogTestRule(test.id, test.id)
			current.Languages = test.languages
			if _, err := NewFileCatalog(root).Save(current, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, test.bucket, test.id+".yaml")); err != nil {
				t.Fatalf("expected new rule in %s bucket: %v", test.bucket, err)
			}
		})
	}
}

func TestFileCatalogLoadsAndUpdatesRulesInArbitraryDirectories(t *testing.T) {
	root := t.TempDir()
	catalog := NewFileCatalog(root)
	current := catalogTestRule("nested-rule", "nested rule")
	if _, err := catalog.Save(current, ""); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(root, "any", "nested-rule.yaml")
	newPath := filepath.Join(root, "teams", "backend", "nested-rule.yaml")
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	entries, err := catalog.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("load arbitrary directory: %+v, %v", entries, err)
	}
	updated := entries[0].Rule
	updated.Description = "updated description"
	updated.Languages = []string{"go"}
	if _, err := catalog.Save(updated, entries[0].Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("edit moved the rule from its custom directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "go", "nested-rule.yaml")); !os.IsNotExist(err) {
		t.Fatalf("edit created a language bucket copy: %v", err)
	}
}

func TestFileCatalogRejectsDuplicateIDsAcrossDirectories(t *testing.T) {
	root := t.TempDir()
	current := catalogTestRule("duplicate-id", "example")
	writeCatalogTestRule(t, filepath.Join(root, "team-a", "duplicate-id.yaml"), current)
	writeCatalogTestRule(t, filepath.Join(root, "team-b", "duplicate-id.yaml"), current)
	var logs bytes.Buffer
	catalog := NewFileCatalogWithLogger(root, slog.New(slog.NewTextHandler(&logs, nil)))
	entries, err := catalog.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("duplicate ID should keep the first rule and skip the duplicate: %+v, %v", entries, err)
	}
	if entries[0].Rule.Name != "example" || !strings.Contains(logs.String(), filepath.Join(root, "team-b", "duplicate-id.yaml")) {
		t.Fatalf("duplicate was not reported and skipped: rules=%+v logs=%s", entries, logs.String())
	}
}

func TestFileCatalogSkipsInvalidRuleFilesAndWarns(t *testing.T) {
	root := t.TempDir()
	writeCatalogTestRule(t, filepath.Join(root, "valid", "valid.yaml"), catalogTestRule("valid", "valid"))

	malformedPath := filepath.Join(root, "unrelated", "broken.yaml")
	if err := os.MkdirAll(filepath.Dir(malformedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(malformedPath, []byte("rules: [not valid"), 0o644); err != nil {
		t.Fatal(err)
	}

	invalid := catalogTestRule("invalid", "invalid")
	invalid.ConfirmationKind = ""
	writeCatalogTestRule(t, filepath.Join(root, "unrelated", "invalid.yaml"), invalid)

	var logs bytes.Buffer
	catalog := NewFileCatalogWithLogger(root, slog.New(slog.NewTextHandler(&logs, nil)))
	entries, err := catalog.List()
	if err != nil || len(entries) != 1 || entries[0].Rule.ID != "valid" {
		t.Fatalf("invalid rules should not block valid rules: %+v, %v", entries, err)
	}
	for _, path := range []string{malformedPath, filepath.Join(root, "unrelated", "invalid.yaml")} {
		if !strings.Contains(logs.String(), path) {
			t.Fatalf("missing warning for %s: %s", path, logs.String())
		}
	}
	if strings.Count(logs.String(), "invalid rule file skipped") != 2 {
		t.Fatalf("expected one warning per invalid file: %s", logs.String())
	}
}

func TestFileCatalogStoresBuiltinOverrideAsUserRule(t *testing.T) {
	root := t.TempDir()
	catalog := NewFileCatalog(root)
	builtin := catalogTestRule("builtin-rule", "builtin rule")
	override := catalogTestRule("builtin-rule", "user override")
	override.Languages = []string{"go"}
	saved, err := catalog.SaveWithBuiltinRevision(override, "", "builtin-revision")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go", "builtin-rule.yaml")); err != nil {
		t.Fatalf("override default path: %v", err)
	}
	users, err := catalog.List()
	if err != nil {
		t.Fatal(err)
	}
	effective, err := MergeCatalogs([]CatalogEntry{{Rule: builtin, Origin: OriginBuiltin, Revision: "builtin-revision"}}, users, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(effective) != 1 || effective[0].Rule.Name != "user override" || !effective[0].Overridden || effective[0].BuiltinChanged {
		t.Fatalf("effective override: %+v", effective)
	}
	if saved.BaseRevision != "builtin-revision" {
		t.Fatalf("override baseline: %+v", saved)
	}
}

func TestFileCatalogSkipsFilenameMismatchAndWarns(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "custom", "different-name.yaml")
	writeCatalogTestRule(t, path, catalogTestRule("expected-id", "example"))
	var logs bytes.Buffer
	entries, err := NewFileCatalogWithLogger(root, slog.New(slog.NewTextHandler(&logs, nil))).List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("filename mismatch should be skipped: %+v, %v", entries, err)
	}
	if !strings.Contains(logs.String(), path) || !strings.Contains(logs.String(), "filename must match ID") {
		t.Fatalf("filename mismatch warning: %s", logs.String())
	}
}

func TestSafeCatalogFilePathRejectsEscapesAndSymlinks(t *testing.T) {
	root := t.TempDir()
	for _, relative := range []string{filepath.Join("..", "outside.yaml"), filepath.Join(root, "absolute.yaml")} {
		if _, err := safeCatalogFilePath(root, relative); err == nil {
			t.Fatalf("accepted unsafe relative path %q", relative)
		}
	}

	outside := t.TempDir()
	link := filepath.Join(root, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}
	if _, err := safeCatalogFilePath(root, filepath.Join("linked", "rule.yaml")); err == nil {
		t.Fatal("accepted a symlinked directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "rule.yaml")); !os.IsNotExist(err) {
		t.Fatalf("unsafe target was created outside the catalog root: %v", err)
	}
}

func TestFileCatalogRejectsSymlinkedLockFile(t *testing.T) {
	root := t.TempDir()
	outsideLock := filepath.Join(t.TempDir(), "external-lock")
	if err := os.WriteFile(outsideLock, []byte("unchanged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideLock, filepath.Join(root, catalogLockName)); err != nil {
		t.Skipf("file symlinks are unavailable: %v", err)
	}
	if _, err := NewFileCatalog(root).Save(catalogTestRule("new-rule", "new rule"), ""); err == nil {
		t.Fatal("accepted a symlinked catalog lock file")
	}
	data, err := os.ReadFile(outsideLock)
	if err != nil || string(data) != "unchanged" {
		t.Fatalf("external lock target changed: %q, %v", data, err)
	}
}

func writeCatalogTestRule(t *testing.T, path string, current Rule) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := yaml.Marshal(RuleFile{Rules: []Rule{current}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileCatalogUsesFileTimeForLegacyRule(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "any", "legacy.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte("rules:\n  - id: legacy\n    name: legacy\n    description: legacy\n    severity: high\n    category: test\n    match: direct\n    confirmation_kind: data\n    locate: CODE\n    sinks: [secret]\n")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	modified := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	catalog := NewFileCatalog(root)
	entries, err := catalog.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("list: %+v, %v", entries, err)
	}
	want := modified.Format(time.RFC3339)
	if entries[0].Rule.CreatedAt != want || entries[0].Rule.UpdatedAt != want {
		t.Fatalf("legacy timestamps: %+v", entries[0].Rule)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || string(unchanged) != string(data) {
		t.Fatalf("legacy rule changed during list: %s, %v", unchanged, err)
	}
	updated, err := catalog.Save(entries[0].Rule, entries[0].Revision)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Rule.CreatedAt != want || updated.Rule.UpdatedAt == want {
		t.Fatalf("saved timestamps: %+v", updated.Rule)
	}
}

func TestRetryWindowsFileOperation(t *testing.T) {
	for _, test := range []struct {
		name      string
		failure   error
		failures  int
		wantCalls int
		wantWaits int
		wantError bool
	}{
		{name: "success", wantCalls: 1},
		{name: "access denied recovers", failure: windowsAccessDenied, failures: 2, wantCalls: 3, wantWaits: 2},
		{name: "sharing violation recovers", failure: windowsSharingViolation, failures: 1, wantCalls: 2, wantWaits: 1},
		{name: "lock violation exhausts budget", failure: windowsLockViolation, failures: ruleFileRenameAttempts, wantCalls: ruleFileRenameAttempts, wantWaits: ruleFileRenameAttempts - 1, wantError: true},
		{name: "permanent error is immediate", failure: os.ErrNotExist, failures: 1, wantCalls: 1, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			var waits []time.Duration
			err := retryWindowsFileOperation(func() error {
				calls++
				if calls <= test.failures {
					if linkErr, ok := test.failure.(*os.LinkError); ok {
						return linkErr
					}
					return &os.LinkError{Op: "rename", Old: "source", New: "destination", Err: test.failure}
				}
				return nil
			}, func(delay time.Duration) { waits = append(waits, delay) })
			if calls != test.wantCalls || len(waits) != test.wantWaits {
				t.Fatalf("calls=%d waits=%v, want calls=%d wait-count=%d", calls, waits, test.wantCalls, test.wantWaits)
			}
			for index, delay := range waits {
				if want := time.Duration(index+1) * ruleFileRenameDelay; delay != want {
					t.Fatalf("wait[%d]=%s, want %s", index, delay, want)
				}
			}
			if test.wantError {
				if !errors.Is(err, test.failure) {
					t.Fatalf("error=%v, want cause %v", err, test.failure)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestFileCatalogRejectsInvalidIDAndAllowsDuplicateName(t *testing.T) {
	catalog := NewFileCatalog(t.TempDir())
	if _, err := catalog.Save(catalogTestRule("../escape", "different"), ""); err == nil {
		t.Fatal("expected invalid ID")
	}
	if _, err := catalog.Save(catalogTestRule("first", "example"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Save(catalogTestRule("first", "duplicate ID"), ""); err == nil {
		t.Fatal("expected duplicate rule ID to require an edit revision")
	}
	if _, err := catalog.Save(catalogTestRule("second", "example"), ""); err != nil {
		t.Fatalf("duplicate name: %v", err)
	}
}
