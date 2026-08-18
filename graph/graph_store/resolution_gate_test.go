package graph_store

import (
	"context"
	"errors"
	"testing"
)

func TestResolutionGateCancellation(t *testing.T) {
	var gate ResolutionGate
	release, err := gate.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = gate.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire error = %v, want context.Canceled", err)
	}
	release()
	secondRelease, err := gate.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	secondRelease()
}
