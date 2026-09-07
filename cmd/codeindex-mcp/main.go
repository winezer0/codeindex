// Package main starts the codeindex MCP HTTP API server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/mcp/httpapi"
	mcpjsonrpc "github.com/winezer0/codeindex/mcp/jsonrpc"
	"github.com/winezer0/codeindex/mcp/toolapi"
	"github.com/winezer0/codeindex/tools/queryserv"
)

type cliArgs struct {
	dbPath          string
	repoPath        string
	addr            string
	transport       string
	maxBodyBytes    int64
	shutdownTimeout time.Duration
}

func main() {
	args, err := parseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if err := run(context.Background(), args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
func parseArgs(args []string, output io.Writer) (cliArgs, error) {
	parsed := cliArgs{
		dbPath:          "codeindex.sqlite",
		addr:            "127.0.0.1:8787",
		transport:       "http",
		maxBodyBytes:    1 << 20,
		shutdownTimeout: 5 * time.Second,
	}
	fs := flag.NewFlagSet("codeindex-mcp", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&parsed.dbPath, "db", parsed.dbPath, "Path to codeindex SQLite database")
	fs.StringVar(&parsed.repoPath, "repo", parsed.repoPath, "Repository root for bounded file and raw text tools")
	fs.StringVar(&parsed.addr, "addr", parsed.addr, "HTTP listen address")
	fs.StringVar(&parsed.transport, "transport", parsed.transport, "Transport: http or stdio")
	fs.Int64Var(&parsed.maxBodyBytes, "max-body-bytes", parsed.maxBodyBytes, "Maximum HTTP request body size")
	fs.DurationVar(&parsed.shutdownTimeout, "shutdown-timeout", parsed.shutdownTimeout, "Graceful shutdown timeout")
	if err := fs.Parse(args); err != nil {
		return cliArgs{}, err
	}
	if parsed.dbPath == "" {
		return cliArgs{}, errors.New("--db must not be empty")
	}
	if parsed.addr == "" {
		return cliArgs{}, errors.New("--addr must not be empty")
	}
	if parsed.transport != "http" && parsed.transport != "stdio" {
		return cliArgs{}, errors.New("--transport must be http or stdio")
	}
	if parsed.maxBodyBytes <= 0 {
		return cliArgs{}, errors.New("--max-body-bytes must be positive")
	}
	if parsed.shutdownTimeout <= 0 {
		return cliArgs{}, errors.New("--shutdown-timeout must be positive")
	}
	return parsed, nil
}
func run(parent context.Context, args cliArgs) (err error) {
	store, err := graph_sqlite.Open(args.dbPath)
	if err != nil {
		return fmt.Errorf("open sqlite store: %w", err)
	}
	defer func() {
		if closeErr := store.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close sqlite store: %w", closeErr)
		}
	}()
	service, err := queryserv.NewServiceWithRoot(store, args.repoPath)
	if err != nil {
		return fmt.Errorf("create mcp service: %w", err)
	}
	registry, err := toolapi.NewRegistry(parent, service)
	if err != nil {
		return fmt.Errorf("create tool registry: %w", err)
	}
	if args.transport == "stdio" {
		server, err := mcpjsonrpc.NewServer(registry)
		if err != nil {
			return fmt.Errorf("create jsonrpc server: %w", err)
		}
		return server.ServeStdio(parent, os.Stdin, os.Stdout)
	}
	server := &http.Server{
		Addr:              args.addr,
		Handler:           httpapi.NewHandler(registry, httpapi.WithMaxBodyBytes(args.maxBodyBytes)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return serve(parent, server, args.shutdownTimeout)
}
func serve(parent context.Context, server *http.Server, shutdownTimeout time.Duration) error {
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		fmt.Fprintf(os.Stderr, "Serving codeindex MCP HTTP API on http://%s\n", server.Addr)
		errCh <- server.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown http server: %w", err)
		}
		err := <-errCh
		if errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, "Server stopped")
			return nil
		}
		return err
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve http: %w", err)
	}
}
