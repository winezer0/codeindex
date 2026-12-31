package projectindex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

// TestPublicationReadinessRunsInsideAdmission prevents hooks from bypassing the final readiness gate.
func TestPublicationReadinessRunsInsideAdmission(t *testing.T) {
	for _, mode := range []ProjectMode{ProjectModeAuto, ProjectModeRebuild, ProjectModeCreateMissing} {
		t.Run(string(mode), func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, indexFileName)
			if mode != ProjectModeCreateMissing {
				require.NoError(t, os.WriteFile(path, []byte("original"), 0o600))
			}
			service := testProjectService(t, os.Stat, func(context.Context, ProjectBuild) error { return nil })
			failure := errors.New("unsealed artifact")
			var events []string
			service.dependencies.ValidateReady = func(context.Context, string) error {
				events = append(events, "validate")
				return failure
			}
			service.dependencies.Publish = func(context.Context, string, string) error { t.Fatal("published unsealed output"); return nil }
			service.dependencies.PublishMissing = service.dependencies.Publish
			_, err := service.PrepareProject(t.Context(), ProjectRequest{
				InputPath: root, Mode: mode,
				BeforePublish: func() { events = append(events, "hook") },
				Publish: func(_ context.Context, publish func() error) error {
					events = append(events, "admission")
					return publish()
				},
			})
			require.ErrorIs(t, err, failure)
			require.Equal(t, []string{"hook", "admission", "validate"}, events)
			if mode != ProjectModeCreateMissing {
				data, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, "original", string(data))
			}
		})
	}
}

// TestUpdateFailureRequiresExplicitRebuildClassification prevents maintenance failures from triggering expensive rebuilds.
func TestUpdateFailureRequiresExplicitRebuildClassification(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, indexFileName), []byte("original"), 0o600))
	failure := errors.New("checkpoint incomplete")
	service := testProjectService(t, os.Stat, func(context.Context, ProjectBuild) error { t.Fatal("unexpected rebuild"); return nil })
	service.dependencies.Update = func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
		return graphdomain.PreparationDiagnostics{Files: 7}, failure
	}
	service.dependencies.Publish = func(context.Context, string, string) error { t.Fatal("published failed update"); return nil }
	result, err := service.PrepareProject(t.Context(), ProjectRequest{InputPath: root, Mode: ProjectModeAuto})
	require.ErrorIs(t, err, failure)
	require.Equal(t, 7, result.Preparation.Files)
	data, err := os.ReadFile(filepath.Join(root, indexFileName))
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
}
