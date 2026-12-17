package lifecycle

import "errors"

// ErrAlreadyRun — повторный вызов App.Run.
var ErrAlreadyRun = errors.New("lifecycle: Run called twice")
