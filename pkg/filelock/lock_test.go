package filelock

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const helperLockPath = "CODEINDEX_FILELOCK_TEST_PATH"

// TestAcquireCoordinatesOwners keeps the stable lock file while transferring ownership.
func TestAcquireCoordinatesOwners(t *testing.T) {
	path := filepath.Join(t.TempDir(), "writer.lock")
	require.NoError(t, os.WriteFile(path, []byte("abandoned"), 0600))
	first, err := Acquire(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, first.Close()) })
	_, err = Acquire(path)
	require.ErrorIs(t, err, ErrBusy)
	require.NoError(t, first.Close())
	require.NoError(t, first.Close())
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "abandoned", string(data))
	second, err := Acquire(path)
	require.NoError(t, err)
	require.NoError(t, second.Close())
}

// TestAcquireBoundaries covers invalid paths, empty locks and retained cleanup errors.
func TestAcquireBoundaries(t *testing.T) {
	var absent *Lock
	require.NoError(t, absent.Close())
	require.NoError(t, new(Lock).Close())
	root := t.TempDir()
	for _, path := range []string{root, filepath.Join(root, "missing", "writer.lock")} {
		_, err := Acquire(path)
		require.Error(t, err)
		require.NotErrorIs(t, err, ErrBusy)
	}
	guard, err := Acquire(filepath.Join(root, "writer.lock"))
	require.NoError(t, err)
	require.NoError(t, guard.file.Close())
	err = guard.Close()
	require.Error(t, err)
	require.Equal(t, err, guard.Close())
}

// TestLockRecoversAfterProcessTermination verifies a killed owner cannot strand future writers.
// This correctness gate also runs in short mode.
func TestLockRecoversAfterProcessTermination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "writer.lock")
	executable, err := os.Executable()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestLockProcessHelper$")
	command.Env = append(os.Environ(), helperLockPath+"="+path)
	command.Stderr = os.Stderr
	output, err := command.StdoutPipe()
	require.NoError(t, err)
	input, err := command.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, command.Start())
	defer func() {
		_ = input.Close()
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	}()
	ready, err := bufio.NewReader(output).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "locked\n", ready)
	_, err = Acquire(path)
	require.ErrorIs(t, err, ErrBusy)
	require.NoError(t, command.Process.Kill())
	require.Error(t, command.Wait())
	recovered, err := Acquire(path)
	require.NoError(t, err)
	require.NoError(t, recovered.Close())
}

// TestLockProcessHelper holds a lock until its parent kills the process or closes stdin.
func TestLockProcessHelper(t *testing.T) {
	path := os.Getenv(helperLockPath)
	if path == "" {
		return
	}
	guard, err := Acquire(path)
	require.NoError(t, err)
	defer func() { require.NoError(t, guard.Close()) }()
	_, err = fmt.Fprintln(os.Stdout, "locked")
	require.NoError(t, err)
	_, err = io.Copy(io.Discard, os.Stdin)
	require.NoError(t, err)
}
