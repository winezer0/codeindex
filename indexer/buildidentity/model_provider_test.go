package buildidentity

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
	"time"
)

func TestCommandModelProviderValidation(t *testing.T) {
	for _, config := range []CommandModelConfig{{Engine: "unknown", Executable: "bridge"}, {Engine: "msbuild"}} {
		if _, err := NewCommandModelProvider(config); err == nil {
			t.Fatalf("config %+v was accepted", config)
		}
	}
	if resolution, handled, err := (ModelProviderFunc(nil)).ResolveModel(Request{}); err != nil || handled || resolution.Status != "" || resolution.Identity != (Identity{}) {
		t.Fatalf("nil model result = %+v, %v, %v", resolution, handled, err)
	}
	if provider, err := NewMSBuildModelProvider("bridge", "--stdio"); err != nil || provider.config.Engine != "msbuild" {
		t.Fatalf("MSBuild provider = %+v, error = %v", provider, err)
	}
	if provider, err := NewGradleToolingModelProvider("bridge", "--stdio"); err != nil || provider.config.Engine != "gradle-tooling" {
		t.Fatalf("Gradle provider = %+v, error = %v", provider, err)
	}
}

func TestCommandModelProviderJSONProtocol(t *testing.T) {
	provider, err := NewCommandModelProvider(CommandModelConfig{
		Engine: "msbuild", Executable: os.Args[0], Arguments: []string{"-test.run=TestCommandModelBridgeProcess"},
		Environment: []string{"GO_BUILD_MODEL_BRIDGE=1"}, Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	resolution, handled, err := provider.ResolveModel(Request{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "service"})
	if err != nil || !handled || resolution.AssemblyID != "workspace::repo::service::assembly::Bridge" {
		t.Fatalf("resolution = %+v, handled = %v, error = %v", resolution, handled, err)
	}
}

func TestCommandModelProviderFailures(t *testing.T) {
	for _, mode := range []string{"invalid-json", "reported-error"} {
		provider, err := NewCommandModelProvider(CommandModelConfig{Engine: "gradle-tooling", Executable: os.Args[0], Arguments: []string{"-test.run=TestCommandModelBridgeProcess"}, Environment: []string{"GO_BUILD_MODEL_BRIDGE=" + mode}})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := provider.ResolveModel(Request{}); err == nil {
			t.Fatalf("mode %q returned no error", mode)
		}
	}
	missing, err := NewCommandModelProvider(CommandModelConfig{Engine: "msbuild", Executable: filepathMissingExecutable()})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := missing.ResolveModel(Request{}); err == nil {
		t.Fatal("missing executable returned no error")
	}
}

func filepathMissingExecutable() string {
	return "definitely-missing-build-model-bridge"
}

func TestCommandModelBridgeProcess(t *testing.T) {
	mode := os.Getenv("GO_BUILD_MODEL_BRIDGE")
	if mode == "" {
		return
	}
	if mode == "invalid-json" {
		_, _ = fmt.Fprint(os.Stdout, "invalid")
		os.Exit(0)
	}
	if mode == "reported-error" {
		_ = json.NewEncoder(os.Stdout).Encode(commandModelResponse{Error: "model failed"})
		os.Exit(0)
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	var request commandModelRequest
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	if request.Engine != "msbuild" {
		t.Fatal(errors.New("unexpected engine"))
	}
	identity, err := BuildAssemblyID(request.Request, "Bridge")
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewEncoder(os.Stdout).Encode(commandModelResponse{Handled: true, Resolution: Resolution{Identity: Identity{AssemblyID: identity}, Status: ResolutionResolved}})
	os.Exit(0)
}
