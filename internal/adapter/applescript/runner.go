package applescript

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// scriptTimeout is the ceiling for a single osascript call, so a stuck Music.app
// request cannot block a caller forever.
const scriptTimeout = 30 * time.Second

// language selects the scripting language osascript interprets.
type language int

const (
	appleScript language = iota
	javaScript
)

// runner executes a script through osascript and returns its stdout. It is the
// single seam between this adapter and the operating system, which keeps the
// rest of the package unit-testable.
type runner interface {
	Run(ctx context.Context, lang language, script string) ([]byte, error)
}

// execRunner runs scripts with the real /usr/bin/osascript.
type execRunner struct {
	// timeout overrides scriptTimeout when set.
	timeout time.Duration
}

func (r execRunner) Run(ctx context.Context, lang language, script string) ([]byte, error) {
	args := make([]string, 0, 4)
	if lang == javaScript {
		args = append(args, "-l", "JavaScript")
	}
	args = append(args, "-e", script)

	limit := scriptTimeout
	if r.timeout > 0 {
		limit = r.timeout
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	cmd := exec.CommandContext(ctx, "osascript", args...)
	killWithChildren(cmd)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("osascript: %w: %s", err, exitErr.Stderr)
		}
		return nil, fmt.Errorf("osascript: %w", err)
	}
	return out, nil
}
