package applescript

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecRunnerTimesOutAHungScript(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "osascript")
	require.NoError(t, os.WriteFile(fake, []byte("#!/bin/sh\nexec sleep 10\n"), 0o700)) //nolint:gosec // test stub must be executable
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	_, err := execRunner{timeout: 100 * time.Millisecond}.Run(context.Background(), javaScript, "x")

	require.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestExecRunnerTimeoutKillsGrandchildren(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	// The stub spawns a background grandchild and records its pid.
	stub := "#!/bin/sh\nsleep 30 &\necho $! > " + pidFile + "\nwait\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "osascript"), []byte(stub), 0o700)) //nolint:gosec // test stub must be executable
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Cancel only once the grandchild exists, so startup speed cannot make this flaky.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for {
			if b, err := os.ReadFile(pidFile); err == nil && strings.TrimSpace(string(b)) != "" { //nolint:gosec // path is under t.TempDir
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	_, err := execRunner{timeout: time.Minute}.Run(ctx, javaScript, "x")
	require.Error(t, err)

	raw, err := os.ReadFile(pidFile) //nolint:gosec // path is under t.TempDir
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	assert.Eventually(t, func() bool { return syscall.Kill(pid, 0) != nil }, 3*time.Second, 50*time.Millisecond, "grandchild should be killed")
}
