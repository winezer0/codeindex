package projectindex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

// TestProjectServicePrepareProject verifies every supported lifecycle decision.
func TestProjectServicePrepareProject(t *testing.T) {
	tests := []struct {
		name       string
		mode       ProjectMode
		exists     bool
		valid      bool
		updateErr  error
		wantBuilds []string
		wantErr    bool
	}{
		{name: "load existing", mode: ProjectModeLoad, exists: true},
		{name: "create missing", mode: ProjectModeCreateMissing, wantBuilds: []string{"generate"}},
		{name: "create missing reuses existing", mode: ProjectModeCreateMissing, exists: true, valid: true},
		{name: "create missing preserves invalid", mode: ProjectModeCreateMissing, exists: true},
		{name: "load missing", mode: ProjectModeLoad, wantErr: true},
		{name: "rebuild", mode: ProjectModeRebuild, exists: true, wantBuilds: []string{"generate"}},
		{name: "auto generate missing", mode: ProjectModeAuto, wantBuilds: []string{"generate"}},
		{name: "auto update valid", mode: ProjectModeAuto, exists: true, valid: true, wantBuilds: []string{"update"}},
		{name: "auto rebuild invalid", mode: ProjectModeAuto, exists: true, wantBuilds: []string{"generate"}},
		{name: "auto rebuild after update failure", mode: ProjectModeAuto, exists: true, valid: true, updateErr: graphdomain.ErrRebuildRequired, wantBuilds: []string{"update", "generate"}},
		{name: "ensure generate missing", mode: ProjectModeEnsure, wantBuilds: []string{"generate"}},
		{name: "ensure reuse valid", mode: ProjectModeEnsure, exists: true, valid: true},
		{name: "ensure rebuild invalid", mode: ProjectModeEnsure, exists: true, wantBuilds: []string{"generate"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "codeindex.sqlite")
			if test.exists {
				if err := os.WriteFile(path, []byte("index"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var builds []string
			generated := graphdomain.PreparationDiagnostics{FailedFiles: []string{"bad.go"}}
			updated := graphdomain.PreparationDiagnostics{QuarantinedFiles: 2}
			service, err := NewProjectService(ProjectDependencies{
				ValidateReady: func(context.Context, string) error { return nil },
				Stat:          os.Stat,
				Validate: func(context.Context, string) error {
					if test.valid {
						return nil
					}
					return errors.New("invalid")
				},
				StagedPath: func(string) (string, func(), error) { return filepath.Join(root, "staged"), func() {}, nil },
				Generate: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
					builds = append(builds, "generate")
					return generated, nil
				},
				Update: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
					builds = append(builds, "update")
					return updated, test.updateErr
				},
				Publish:        func(context.Context, string, string) error { return nil },
				PublishMissing: func(context.Context, string, string) error { return nil },
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := service.PrepareProject(context.Background(), ProjectRequest{InputPath: root, Mode: test.mode})
			if (err != nil) != test.wantErr {
				t.Fatalf("PrepareProject() error = %v, wantErr %v", err, test.wantErr)
			}
			if len(builds) != len(test.wantBuilds) {
				t.Fatalf("builds = %v, want %v", builds, test.wantBuilds)
			}
			for index := range builds {
				if builds[index] != test.wantBuilds[index] {
					t.Fatalf("builds = %v, want %v", builds, test.wantBuilds)
				}
			}
			var want *graphdomain.PreparationDiagnostics
			if len(builds) > 0 {
				want = &updated
				if builds[len(builds)-1] == "generate" {
					want = &generated
				}
			}
			if !reflect.DeepEqual(result.Preparation, want) {
				t.Fatalf("preparation=%+v want=%+v", result.Preparation, want)
			}
		})
	}
}

func TestProjectServicePassesSemanticConfigToBuild(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "codeindex.sqlite")
	var got ProjectBuild
	service, err := NewProjectService(ProjectDependencies{
		ValidateReady: func(context.Context, string) error { return nil },
		Stat:          os.Stat,
		Validate:      func(context.Context, string) error { return errors.New("invalid") },
		StagedPath:    func(string) (string, func(), error) { return filepath.Join(root, "staged"), func() {}, nil },
		Generate: func(_ context.Context, build ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			got = build
			return graphdomain.PreparationDiagnostics{}, nil
		},
		Update: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			return graphdomain.PreparationDiagnostics{}, nil
		},
		Publish: func(context.Context, string, string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	want := SemanticConfig{EnableLSP: true, EnableSCIP: false, EnableTSTypes: true, EnableGoAnalysis: true}
	if _, err := service.PrepareProject(context.Background(), ProjectRequest{InputPath: root, Mode: ProjectModeRebuild, SemanticConfig: want, FullValueFlowEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if got.SemanticConfig != want {
		t.Fatalf("build semantic config = %+v, want %+v", got.SemanticConfig, want)
	}
	if got.OutputPath == path {
		t.Fatal("build should use a staged output path")
	}
	if !got.FullValueFlowEnabled {
		t.Fatal("build dropped the full-value-flow capability")
	}
}

func TestProjectServiceRebuildsWhenIndexBuildCapabilityChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "codeindex.sqlite")
	if err := os.WriteFile(path, []byte("published index"), 0o600); err != nil {
		t.Fatal(err)
	}
	var builds []ProjectBuild
	service, err := NewProjectService(ProjectDependencies{
		ValidateReady: func(context.Context, string) error { return nil },
		Stat:          os.Stat,
		Validate:      func(context.Context, string) error { return nil },
		ValidateRequest: func(_ context.Context, _ string, request ProjectRequest) error {
			if request.FullValueFlowEnabled {
				return errors.New("published index lacks requested full value flow")
			}
			return nil
		},
		StagedPath: func(string) (string, func(), error) { return filepath.Join(root, "staged"), func() {}, nil },
		Generate: func(_ context.Context, build ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			builds = append(builds, build)
			return graphdomain.PreparationDiagnostics{}, nil
		},
		Update: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			t.Fatal("capability change must replace, not incrementally update")
			return graphdomain.PreparationDiagnostics{}, nil
		},
		Publish: func(context.Context, string, string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.PrepareProject(context.Background(), ProjectRequest{InputPath: root, Mode: ProjectModeEnsure, FullValueFlowEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != graphdomain.ActionGenerated || len(builds) != 1 || !builds[0].FullValueFlowEnabled {
		t.Fatalf("capability change did not trigger a full build: result=%+v builds=%+v", result, builds)
	}
}

func TestProjectServiceBuildsAndReportsDataflowOff(t *testing.T) {
	root := t.TempDir()
	var got ProjectBuild
	service, err := NewProjectService(ProjectDependencies{
		Stat: os.Stat, Validate: func(context.Context, string) error { return nil },
		ValidateReady: func(context.Context, string) error { return nil },
		StagedPath:    func(string) (string, func(), error) { return filepath.Join(root, "staged"), func() {}, nil },
		Generate: func(_ context.Context, build ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			got = build
			return graphdomain.PreparationDiagnostics{}, nil
		},
		Update: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
			return graphdomain.PreparationDiagnostics{}, nil
		},
		Publish: func(context.Context, string, string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.PrepareProject(t.Context(), ProjectRequest{InputPath: root, Mode: ProjectModeRebuild, DataflowMode: DataflowModeOff})
	if err != nil {
		t.Fatal(err)
	}
	if got.DataflowMode != DataflowModeOff || got.FullValueFlowEnabled || result.DataflowMode != DataflowModeOff || result.BaseValueFlowEnabled || result.FullValueFlowEnabled {
		t.Fatalf("off capability leaked through preparation: build=%+v result=%+v", got, result)
	}
}
