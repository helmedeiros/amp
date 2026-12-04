package tui

import (
	"context"
	"sync"
)

// tabLoads tracks the in-flight load of each tab so that starting a new load
// cancels the one it supersedes. Without it, every tab switch or library change
// stacks another slow Music.app read on top of the running one.
type tabLoads struct {
	mu      sync.Mutex
	cancels []context.CancelFunc
}

func newTabLoads(tabs int) *tabLoads {
	return &tabLoads{cancels: make([]context.CancelFunc, tabs)}
}

// begin cancels the tab's previous load and returns the context for the new one.
// A nil tabLoads just hands back the parent context.
func (l *tabLoads) begin(parent context.Context, tab tabID) context.Context {
	if l == nil {
		return parent
	}
	ctx, cancel := context.WithCancel(parent)
	l.mu.Lock()
	defer l.mu.Unlock()
	if prev := l.cancels[tab]; prev != nil {
		prev()
	}
	l.cancels[tab] = cancel
	return ctx
}
