package music

import "errors"

// MaxQueueSize is the most tracks amp keeps in its queue. It bounds how far
// repeated or broad adds can grow the queue, and so how long it takes to read.
const MaxQueueSize = 1000

// ErrQueueFull reports that adding stopped because the queue reached
// MaxQueueSize. Tracks added before the limit are still in the queue.
var ErrQueueFull = errors.New("queue is full")
