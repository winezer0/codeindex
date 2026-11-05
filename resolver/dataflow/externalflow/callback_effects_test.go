package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCapturedEffectsRespectScopeAndAdmission prevents unknown callbacks from bypassing owner and budget policy.
func TestCapturedEffectsRespectScopeAndAdmission(t *testing.T) {
	call := &basetypes.Edge{From: "owner", To: "callee"}
	output := &basetypes.Node{ID: "output"}
	pass := materializer{}
	require.NoError(t, pass.bindCapturedOutput(t.Context(), call, "captured", output))
	sentinel := errors.New("scope policy failure")
	pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
	require.ErrorIs(t, pass.bindCapturedOutput(t.Context(), call, "captured", output), sentinel)
	pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return true, nil }
	pass.policy.Admit = func(string) error { return sentinel }
	require.ErrorIs(t, pass.bindCapturedOutput(t.Context(), call, "captured", output), sentinel)
	pass.indexReceiverState(nil)
	require.ErrorIs(t, pass.noteStateDependency(call, "captured"), sentinel)
	pass.policy.Admit = func(string) error { return nil }
	require.NoError(t, pass.noteStateDependency(call, "captured"))
	pass.policy.Admit = func(string) error { return sentinel }
	require.NoError(t, pass.noteStateDependency(call, "captured"), "deduplicated evidence must not consume admission twice")
}
