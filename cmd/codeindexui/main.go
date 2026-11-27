// Command codeindexui serves the standalone CodeIndex graph workbench.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/flowhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/projecthttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/projectindex/adapter"
	"github.com/winezer0/codeindex/ruleengine/catalog"
	"github.com/winezer0/codeindex/ruleengine/rulehttp"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

const (
	defaultPort           = 28080
	shutdownTimeout       = 30 * time.Second
	frontendPath          = "frontend/dist"
	ruleDirectorySelected = "rule directory selected"
)

//go:embed frontend/dist
var frontend embed.FS

// main runs the graph workbench and reports startup failures.
func main() {
	if handled, err := adapter.RunIndexWorkerMode(os.Args[1:], os.Stdin, os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// newWorkbench composes native CodeIndex services without an audit application.
func newWorkbench(assets fs.FS, options ...scanconfig.RuleConfig) (http.Handler, *workspace.State, error) {
	var settings scanconfig.RuleConfig
	if len(options) > 0 {
		settings = options[0]
	}
	directory, err := catalog.ResolveUserDirectory(settings.UserDir)
	if err != nil {
		return nil, nil, err
	}
	settings.UserDir = directory.Path
	slog.Info(ruleDirectorySelected, "path", directory.Path, "source", directory.Source)
	projects, err := adapter.NewLocalProjectService()
	if err != nil {
		return nil, nil, err
	}
	indexes, err := adapter.NewLocalLoader()
	if err != nil {
		return nil, nil, err
	}
	state := workspace.New(workspace.Dependencies{ProjectIndexes: projects, GraphIndexes: indexes, Logger: slog.Default(), PublicError: httpapi.PublicErrorText})
	mux := http.NewServeMux()
	projecthttp.Register(mux, state)
	graphhttp.Register(mux, state)
	flowhttp.Register(mux, state)
	rules := catalog.New(settings)
	lifecycle := rulehttp.Register(mux, rules, rulehttp.Transport{JSON: httpapi.WriteJSON, Error: httpapi.WriteError, Decode: httpapi.DecodeJSONBody})
	registerRuleScan(mux, state, rules, settings)
	mux.HandleFunc("GET /api/", http.NotFound)
	mux.HandleFunc("POST /api/", http.NotFound)
	if assets != nil {
		mux.Handle("GET /", http.FileServer(http.FS(assets)))
	}
	return &ruleWorkbenchHandler{Handler: mux, rules: lifecycle}, state, nil
}

// run serves embedded assets until cancellation and drains project tasks before exit.
func run() error {
	settings, err := parseWorkbenchOptions(os.Args[1:])
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serveWorkbench(ctx, settings)
}

// serveWorkbench owns the HTTP and rule resources until the supplied context is canceled.
func serveWorkbench(ctx context.Context, settings workbenchOptions) (runErr error) {
	assets, err := fs.Sub(frontend, frontendPath)
	if err != nil {
		return err
	}
	handler, state, err := newWorkbench(assets, settings.Rule)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", settings.Port), Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		runErr = errors.Join(runErr, server.Shutdown(ctx), handler.(*ruleWorkbenchHandler).rules.Shutdown(ctx), state.Shutdown(ctx))
	}()
	errorsCh := make(chan error, 1)
	go func() { errorsCh <- server.ListenAndServe() }()
	fmt.Printf("CodeIndex workbench: http://%s\n", server.Addr)
	select {
	case <-ctx.Done():
		return nil
	case err := <-errorsCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
