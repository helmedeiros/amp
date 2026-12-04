package applescript

import (
	"context"
	"os"
	"path/filepath"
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
