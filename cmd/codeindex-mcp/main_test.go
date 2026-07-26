package main

import (
	"io"
	"testing"
	"time"
)

func TestParseArgsDefaults(t *testing.T) {
	got, err := parseArgs(nil, io.Discard)
	if err != nil {
		t.Fatalf("parseArgs defaults: %v", err)
	}
	if got.dbPath != "codeindex.sqlite" {
		t.Fatalf("dbPath = %q, want codeindex.sqlite", got.dbPath)
	}
	if got.addr != "127.0.0.1:8787" {
		t.Fatalf("addr = %q, want 127.0.0.1:8787", got.addr)
	}
	if got.transport != "http" {
		t.Fatalf("transport = %q, want http", got.transport)
	}
	if got.maxBodyBytes != 1<<20 {
		t.Fatalf("maxBodyBytes = %d, want %d", got.maxBodyBytes, 1<<20)
	}
	if got.shutdownTimeout != 5*time.Second {
		t.Fatalf("shutdownTimeout = %s, want 5s", got.shutdownTimeout)
	}
}

func TestParseArgsCustomValues(t *testing.T) {
	got, err := parseArgs([]string{
		"--db", "graph.sqlite",
		"--addr", "127.0.0.1:9000",
		"--transport", "stdio",
		"--max-body-bytes", "2048",
		"--shutdown-timeout", "3s",
	}, io.Discard)
	if err != nil {
		t.Fatalf("parseArgs custom: %v", err)
	}
	if got.dbPath != "graph.sqlite" || got.addr != "127.0.0.1:9000" {
		t.Fatalf("got = %+v, want custom path and address", got)
	}
	if got.transport != "stdio" {
		t.Fatalf("transport = %q, want stdio", got.transport)
	}
	if got.maxBodyBytes != 2048 || got.shutdownTimeout != 3*time.Second {
		t.Fatalf("got = %+v, want custom limits", got)
	}
}

func TestParseArgsValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "empty db", args: []string{"--db", ""}},
		{name: "empty addr", args: []string{"--addr", ""}},
		{name: "bad transport", args: []string{"--transport", "tcp"}},
		{name: "bad max body", args: []string{"--max-body-bytes", "0"}},
		{name: "bad timeout", args: []string{"--shutdown-timeout", "0s"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseArgs(tc.args, io.Discard); err == nil {
				t.Fatalf("parseArgs(%v) err = nil, want error", tc.args)
			}
		})
	}
}
