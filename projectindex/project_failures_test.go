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

// TestProjectBuildFailureDiagnostics verifies failed attempts retain their diagnostics and release staging resources.
func TestProjectBuildFailureDiagnostics(t *testing.T) {
	failure := errors.New("preparation failure")
	for _, test := range []struct {
		name         string
		mode         ProjectMode
		stageError   error
		buildError   error
		publishError error
		cancel       bool
		wrapped      bool
		wantError    error
		wantBuilds   []string
		wantCleanup  int
	}{
		{name: "staging", mode: ProjectModeRebuild, stageError: failure, wantError: failure},
		{name: "generation", mode: ProjectModeRebuild, buildError: failure, wantError: failure, wantBuilds: []string{"generate"}, wantCleanup: 1},
		{name: "canceled update", mode: ProjectModeAuto, buildError: context.Canceled, wantError: context.Canceled, wantBuilds: []string{"update"}, wantCleanup: 1},
		{name: "expired update", mode: ProjectModeAuto, buildError: context.DeadlineExceeded, wantError: context.DeadlineExceeded, wantBuilds: []string{"update"}, wantCleanup: 1},
		{name: "publication", mode: ProjectModeRebuild, publishError: failure, wantError: failure, wantBuilds: []string{"generate"}, wantCleanup: 1},
		{name: "publication wrapper", mode: ProjectModeRebuild, wrapped: true, publishError: failure, wantError: failure, wantBuilds: []string{"generate"}, wantCleanup: 1},
		{name: "canceled before publication", mode: ProjectModeRebuild, cancel: true, wantError: context.Canceled, wantBuilds: []string{"generate"}, wantCleanup: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, indexFileName), []byte("index"), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			diagnostics := graphdomain.PreparationDiagnostics{FailedFiles: []string{"broken.go"}, Errors: []graphdomain.PreparationError{{FilePath: "broken.go", Error: "extraction failed"}}}
			var builds []string
			cleanupCalls, publishCalls := 0, 0
			service, err := NewProjectService(ProjectDependencies{
				ValidateReady: func(context.Context, string) error { return nil },
				Stat:          os.Stat, Validate: func(context.Context, string) error { return nil },
				StagedPath: func(path string) (string, func(), error) {
					return path + ".staged", func() { cleanupCalls++ }, test.stageError
				},
				Generate: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
					builds = append(builds, "generate")
					return diagnostics, test.buildError
				},
				Update: func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
					builds = append(builds, "update")
					return diagnostics, test.buildError
				},
				Publish: func(context.Context, string, string) error { publishCalls++; return test.publishError },
			})
			if err != nil {
				t.Fatal(err)
			}
			var stages []string
			request := ProjectRequest{InputPath: root, Mode: test.mode, Progress: func(stage string) { stages = append(stages, stage) }}
			if test.cancel {
				request.BeforePublish = cancel
			}
			if test.wrapped {
				request.Publish = func(_ context.Context, publish func() error) error { return publish() }
			}
			result, err := service.PrepareProject(ctx, request)
			if !errors.Is(err, test.wantError) || !reflect.DeepEqual(builds, test.wantBuilds) || cleanupCalls != test.wantCleanup {
				t.Fatalf("error=%v builds=%v cleanup=%d; want %v, %v, %d", err, builds, cleanupCalls, test.wantError, test.wantBuilds, test.wantCleanup)
			}
			want := diagnostics
			if test.stageError != nil {
				want = graphdomain.PreparationDiagnostics{}
			}
			if result.Preparation == nil || !reflect.DeepEqual(*result.Preparation, want) {
				t.Fatalf("preparation=%+v, want %+v", result.Preparation, want)
			}
			wantStages := []string{"resolving", "indexing"}
			if test.mode == ProjectModeRebuild {
				wantStages = []string{"resolving", "removing", "indexing"}
			}
			if test.stageError == nil && test.buildError == nil {
				wantStages = append(wantStages, ProgressPublishing)
			}
			if !reflect.DeepEqual(stages, wantStages) || (test.cancel && publishCalls != 0) {
				t.Fatalf("stages=%v publication calls=%d", stages, publishCalls)
			}
		})
	}
}

// TestProjectEntryFailures verifies dependency, input inspection and mutation veto boundaries.
func TestProjectEntryFailures(t *testing.T) {
	for _, name := range []string{"dependencies", "nil service", "mode", "root inspection", "index inspection", "mutation veto", "unsupported file", "test policy"} {
		t.Run(name, func(t *testing.T) {
			failure := errors.New("entry failure")
			root := t.TempDir()
			service := testProjectService(t, os.Stat, func(context.Context, ProjectBuild) error { t.Fatal("failed entry must not build"); return nil })
			request := ProjectRequest{InputPath: root, Mode: ProjectModeRebuild}
			switch name {
			case "dependencies":
				if _, err := NewProjectService(ProjectDependencies{}); err == nil {
					t.Fatal("missing dependencies were accepted")
				}
				return
			case "nil service":
				service = nil
			case "mode":
				request.Mode = ProjectMode("invalid")
			case "root inspection":
				service.dependencies.Stat = func(string) (os.FileInfo, error) { return nil, failure }
			case "index inspection":
				service.dependencies.Stat = func(path string) (os.FileInfo, error) {
					if path == root {
						return os.Stat(root)
					}
					return nil, failure
				}
			case "mutation veto":
				request.BeforeMutation = func(string) error { return failure }
			case "unsupported file", "test policy":
				fileName := "input.go"
				if name == "test policy" {
					fileName = indexFileName
					request.IncludeTestFiles = true
				}
				request.InputPath = filepath.Join(root, fileName)
				if err := os.WriteFile(request.InputPath, []byte("input"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if result, err := service.PrepareProject(t.Context(), request); err == nil || !reflect.DeepEqual(result, ProjectResult{}) {
				t.Fatalf("failed entry = %+v, %v", result, err)
			}
		})
	}
}
