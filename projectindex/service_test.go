package projectindex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
	"github.com/winezer0/codeindex/projectindex/indexpath"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type testProvider struct {
	stats         *toolscontract.GraphStats
	statsErr      error
	closeErr      error
	closed        bool
	closeCalls    int
	rawStatsCalls int
}

func (provider *testProvider) Stats(context.Context, toolscontract.StatsQuery) (*toolscontract.GraphStats, error) {
	provider.rawStatsCalls++
	return provider.stats, provider.statsErr
}

func (provider *testProvider) Close() error {
	provider.closeCalls++
	provider.closed = true
	return provider.closeErr
}

// WithContextReadSession supplies native facts for validation instead of a separate backend statistics result.
func (provider *testProvider) WithContextReadSession(ctx context.Context, callback func(graph_store.ContextReader) error) error {
	if provider.statsErr != nil {
		return provider.statsErr
	}
	graph := graph_memory.New()
	if provider.stats != nil {
		for index := range provider.stats.TotalNodes {
			if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: strconv.Itoa(index), Kind: basetypes.KindFunction}); err != nil {
				return err
			}
		}
	}
	return callback(graph)
}

// TestServiceCreateMissingRequiresCreateOnlyPublication verifies restricted publication is never replaced by ordinary writes.
func TestServiceCreateMissingRequiresCreateOnlyPublication(t *testing.T) {
	root := t.TempDir()
	projects := testProjectService(t, os.Stat, func(context.Context, ProjectBuild) error { return nil })
	provider := &testProvider{stats: &toolscontract.GraphStats{TotalNodes: 1}}
	service, err := NewService(Dependencies{
		Open: func(context.Context, string) (codequery.PublicationBackend, error) { return provider, nil },
	}, projects)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateMissing(t.Context(), root, false); err == nil || err.Error() != createOnlyPublicationUnavailable {
		t.Fatalf("unrestricted publication accepted: %v", err)
	}
	projects.dependencies.PublishMissing = func(context.Context, string, string) error { return nil }
	index, err := service.CreateMissing(t.Context(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if index.Action != graphdomain.ActionGenerated {
		t.Fatalf("missing index action=%s", index.Action)
	}
	if err := index.Close(nil); err != nil {
		t.Fatal(err)
	}
}

// TestServicePrepare verifies generated and reused index lifecycles.
func TestServicePrepare(t *testing.T) {
	tests := []struct {
		name   string
		exists bool
		want   graphdomain.Action
	}{
		{name: "generate missing index", want: graphdomain.ActionGenerated},
		{name: "reuse existing index", exists: true, want: graphdomain.ActionReused},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, indexFileName)
			if test.exists {
				if err := os.WriteFile(path, []byte("index"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			generated := false
			provider := &testProvider{stats: &toolscontract.GraphStats{TotalNodes: 1}}
			projects := testProjectService(t, os.Stat, func(context.Context, ProjectBuild) error {
				generated = true
				return nil
			})
			service, err := NewService(Dependencies{
				Open: func(context.Context, string) (codequery.PublicationBackend, error) { return provider, nil },
			}, projects)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := service.Prepare(context.Background(), root, false)
			if err != nil || prepared.Action != test.want || generated == test.exists {
				t.Fatalf("Prepare() = %#v, %v; generated=%v", prepared, err, generated)
			}
			if prepared.Queries == nil {
				t.Fatal("Prepare() did not return a public query owner")
			}
			if prepared.FullValueFlowStatus != "disabled" || provider.rawStatsCalls != 0 {
				t.Fatalf("full value-flow status=%q raw statistics calls=%d", prepared.FullValueFlowStatus, provider.rawStatsCalls)
			}
			if err := prepared.Close(nil); err != nil || !provider.closed {
				t.Fatalf("Close() = %v; closed=%v", err, provider.closed)
			}
			if err := prepared.Queries.WithService(t.Context(), func(*codequery.Service) error { t.Fatal("closed owner admitted query"); return nil }); !errors.Is(err, codequery.ErrSessionClosed) {
				t.Fatalf("adapter query after owner close=%v, want ErrSessionClosed", err)
			}
			if err := prepared.Queries.Close(); err != nil || provider.closeCalls != 1 {
				t.Fatalf("owner reclose=%v backend close calls=%d, want one", err, provider.closeCalls)
			}
		})
	}
}

// TestServicePreparePropagatesTestFilePolicy verifies generation receives request policy.
func TestServicePreparePropagatesTestFilePolicy(t *testing.T) {
	root := t.TempDir()
	provider := &testProvider{stats: &toolscontract.GraphStats{TotalNodes: 1}}
	var received bool
	var semantic SemanticConfig
	projects := testProjectService(t, os.Stat, func(_ context.Context, build ProjectBuild) error {
		received = build.IncludeTestFiles
		semantic = build.SemanticConfig
		return nil
	})
	service, err := NewService(Dependencies{
		Open: func(context.Context, string) (codequery.PublicationBackend, error) { return provider, nil },
	}, projects)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := service.Prepare(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := prepared.Close(nil); err != nil {
		t.Fatal(err)
	}
	if !received {
		t.Fatal("Prepare() dropped IncludeTestFiles")
	}
	want := SemanticConfig{EnableGoAnalysis: true, EnableStdlibCallableFallback: true}
	if semantic != want {
		t.Fatalf("Prepare() semantic config = %+v, want %+v", semantic, want)
	}
}

func TestServicePrepareWithOptionsPropagatesExclusions(t *testing.T) {
	root := t.TempDir()
	provider := &testProvider{stats: &toolscontract.GraphStats{TotalNodes: 1}}
	var received []string
	var override bool
	var observed []string
	var progress []IndexProgress
	projects := testProjectService(t, os.Stat, func(_ context.Context, build ProjectBuild) error {
		received = append([]string(nil), build.ExcludePatterns...)
		override = build.OverrideBuiltinExclusions
		build.Progress(IndexProgress{Phase: "phase1_parse", Completed: 2, Total: 3, Workers: 4})
		return nil
	})
	service, err := NewService(Dependencies{
		Open: func(context.Context, string) (codequery.PublicationBackend, error) { return provider, nil },
	}, projects)
	if err != nil {
		t.Fatal(err)
	}
	patterns := []string{"vendor/", "**/generated/**"}
	prepared, err := service.PrepareWithOptions(t.Context(), root, PrepareOptions{ExcludePatterns: patterns, OverrideBuiltinExclusions: true,
		Progress: func(phase string) { observed = append(observed, phase) }, IndexProgress: func(value IndexProgress) { progress = append(progress, value) }})
	if err != nil {
		t.Fatal(err)
	}
	if err := prepared.Close(nil); err != nil {
		t.Fatal(err)
	}
	if len(received) != len(patterns) || received[0] != patterns[0] || received[1] != patterns[1] {
		t.Fatalf("index exclusions = %v", received)
	}
	if !override {
		t.Fatal("index preparation dropped OverrideBuiltinExclusions")
	}
	legacyProgress := 0
	for _, event := range progress {
		if event.Phase == "phase1_parse" && event.Operation == "" && event.Completed == 2 && event.Total == 3 && event.Workers == 4 {
			legacyProgress++
		}
	}
	if strings.Join(observed, ",") != "resolving,removing,indexing,publishing" || legacyProgress != 1 || len(progress) < 4 {
		t.Fatal(observed, progress)
	}
	if prepared.Path != indexpath.Path(root, false) {
		t.Fatalf("prepared path = %q", prepared.Path)
	}
}

// TestServiceErrors verifies dependency, filesystem, generation, open, validation, and close failures.
func TestServiceErrors(t *testing.T) {
	if _, err := NewService(Dependencies{}, nil); err == nil {
		t.Fatal("NewService() error = nil")
	}
	if _, err := (*Service)(nil).Prepare(context.Background(), "root", false); err == nil {
		t.Fatal("nil Prepare() error = nil")
	}
	projects := testProjectService(t, func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }, func(context.Context, ProjectBuild) error { return nil })
	base := func(provider *testProvider) Dependencies {
		return Dependencies{
			Open: func(context.Context, string) (codequery.PublicationBackend, error) { return provider, nil },
		}
	}
	tests := []struct {
		name   string
		mutate func(*Dependencies)
		value  *testProvider
	}{
		{name: "open", value: &testProvider{}, mutate: func(deps *Dependencies) {
			deps.Open = func(context.Context, string) (codequery.PublicationBackend, error) { return nil, errors.New("failed") }
		}},
		{name: "nil backend", value: nil, mutate: func(deps *Dependencies) {
			deps.Open = func(context.Context, string) (codequery.PublicationBackend, error) { return nil, nil }
		}},
		{name: "empty", value: &testProvider{}, mutate: func(*Dependencies) {}},
		{name: "stats", value: &testProvider{statsErr: errors.New("failed")}, mutate: func(*Dependencies) {}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			deps := base(test.value)
			test.mutate(&deps)
			service, err := NewService(deps, projects)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Prepare(context.Background(), "root", false); err == nil {
				t.Fatal("Prepare() error = nil")
			}
		})
	}
	closeFailure := errors.New("close failed")
	provider := &testProvider{closeErr: closeFailure}
	owner, err := codequery.NewSession(codequery.SessionConfig{Source: provider, Closer: provider})
	if err != nil {
		t.Fatal(err)
	}
	prepared := &PreparedIndex{Queries: owner}
	if err := prepared.Close(errors.New("scan failed")); !errors.Is(err, closeFailure) {
		t.Fatalf("Close() = %v", err)
	}
	if err := prepared.Close(nil); !errors.Is(err, closeFailure) || provider.closeCalls != 1 {
		t.Fatalf("second Close() = %v; close calls=%d, want one release and the original failure", err, provider.closeCalls)
	}
	if err := prepared.Queries.WithService(t.Context(), func(*codequery.Service) error { t.Fatal("closed owner admitted a query"); return nil }); !errors.Is(err, codequery.ErrSessionClosed) {
		t.Fatalf("query after Close() = %v; want ErrSessionClosed", err)
	}
	if err := (*PreparedIndex)(nil).Close(nil); err != nil {
		t.Fatalf("nil Close() = %v", err)
	}
}

func testProjectService(t *testing.T, stat func(string) (os.FileInfo, error), generate func(context.Context, ProjectBuild) error) *ProjectService {
	t.Helper()
	service, err := NewProjectService(ProjectDependencies{
		ValidateReady: func(context.Context, string) error { return nil },
		Stat:          stat, Validate: func(context.Context, string) error { return nil },
		StagedPath: func(path string) (string, func(), error) { return path + ".staged", func() {}, nil },
		Generate: func(ctx context.Context, build ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			return graphdomain.PreparationDiagnostics{}, generate(ctx, build)
		},
		Update: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			return graphdomain.PreparationDiagnostics{}, nil
		},
		Publish: func(context.Context, string, string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

// TestServiceLoadPropagatesCancellation verifies the caller context reaches backend acquisition.
func TestServiceLoadPropagatesCancellation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, indexFileName)
	const original = "published index"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	projects := testProjectService(t, os.Stat, func(context.Context, ProjectBuild) error { t.Fatal("load started generation"); return nil })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	provider := &testProvider{stats: &toolscontract.GraphStats{TotalNodes: 1}}
	opened := false
	service, err := NewService(Dependencies{Open: func(received context.Context, receivedPath string) (codequery.PublicationBackend, error) {
		if received != ctx || receivedPath != path {
			t.Fatalf("backend received wrong request context or path: %v", receivedPath)
		}
		opened = true
		cancel()
		return provider, nil
	}}, projects)
	if err != nil {
		t.Fatal(err)
	}
	index, err := service.Load(ctx, root, false)
	if index != nil || !errors.Is(err, context.Canceled) || !opened || provider.closeCalls != 1 {
		t.Fatalf("load=%v error=%v opened=%v closes=%d", index, err, opened, provider.closeCalls)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != original {
		t.Fatalf("load modified index: %q %v", data, err)
	}
}
