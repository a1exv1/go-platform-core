package health

import "errors"

var (
	// ErrNotStarted — readiness запрошена до MarkStarted.
	ErrNotStarted = errors.New("health: not started")
	// ErrShuttingDown — readiness запрошена после MarkShuttingDown.
	ErrShuttingDown = errors.New("health: shutting down")
)
