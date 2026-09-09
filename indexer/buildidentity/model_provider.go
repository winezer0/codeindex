package buildidentity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ModelProvider resolves identities from an authoritative external build model.
type ModelProvider interface {
	ResolveModel(Request) (Resolution, bool, error)
}

// ModelProviderFunc adapts a function to ModelProvider.
type ModelProviderFunc func(Request) (Resolution, bool, error)

// ResolveModel invokes the adapted model provider.
func (fn ModelProviderFunc) ResolveModel(request Request) (Resolution, bool, error) {
	if fn == nil {
		return Resolution{}, false, nil
	}
	return fn(request)
}

// CommandModelConfig configures an opt-in MSBuild or Gradle Tooling bridge.
type CommandModelConfig struct {
	Engine      string
	Executable  string
	Arguments   []string
	Environment []string
	Timeout     time.Duration
}

// CommandModelProvider exchanges JSON with an external build-model bridge.
type CommandModelProvider struct {
	config CommandModelConfig
}

type commandModelRequest struct {
	Engine  string  `json:"engine"`
	Request Request `json:"request"`
}

type commandModelResponse struct {
	Handled    bool       `json:"handled"`
	Resolution Resolution `json:"resolution"`
	Error      string     `json:"error"`
}

// NewCommandModelProvider creates an explicit external model adapter.
func NewCommandModelProvider(config CommandModelConfig) (*CommandModelProvider, error) {
	config.Engine = strings.TrimSpace(config.Engine)
	config.Executable = strings.TrimSpace(config.Executable)
	if config.Engine != "msbuild" && config.Engine != "gradle-tooling" {
		return nil, fmt.Errorf("unsupported build-model engine %q", config.Engine)
	}
	if config.Executable == "" {
		return nil, fmt.Errorf("build-model executable is required")
	}
	if config.Timeout <= 0 {
		config.Timeout = 30 * time.Second
	}
	return &CommandModelProvider{config: config}, nil
}

// NewMSBuildModelProvider creates an opt-in MSBuild evaluation bridge.
func NewMSBuildModelProvider(executable string, arguments ...string) (*CommandModelProvider, error) {
	return NewCommandModelProvider(CommandModelConfig{Engine: "msbuild", Executable: executable, Arguments: arguments})
}

// NewGradleToolingModelProvider creates an opt-in Gradle Tooling bridge.
func NewGradleToolingModelProvider(executable string, arguments ...string) (*CommandModelProvider, error) {
	return NewCommandModelProvider(CommandModelConfig{Engine: "gradle-tooling", Executable: executable, Arguments: arguments})
}

// ResolveModel invokes the configured bridge without a shell.
func (provider *CommandModelProvider) ResolveModel(request Request) (Resolution, bool, error) {
	if provider == nil {
		return Resolution{}, false, nil
	}
	payload, err := json.Marshal(commandModelRequest{Engine: provider.config.Engine, Request: request})
	if err != nil {
		return Resolution{}, false, fmt.Errorf("marshal build-model request: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), provider.config.Timeout)
	defer cancel()
	command := exec.CommandContext(ctx, provider.config.Executable, provider.config.Arguments...)
	command.Env = append(os.Environ(), provider.config.Environment...)
	command.Stdin = bytes.NewReader(payload)
	output, err := command.Output()
	if err != nil {
		return Resolution{}, false, fmt.Errorf("run %s build-model bridge: %w", provider.config.Engine, err)
	}
	var response commandModelResponse
	if err := json.Unmarshal(output, &response); err != nil {
		return Resolution{}, false, fmt.Errorf("decode %s build-model response: %w", provider.config.Engine, err)
	}
	if response.Error != "" {
		return Resolution{}, false, fmt.Errorf("%s build-model bridge: %s", provider.config.Engine, response.Error)
	}
	return response.Resolution, response.Handled, nil
}
