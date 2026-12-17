package health

import "context"

// Checker — проверка готовности или живости.
type Checker interface {
	Name() string
	Check(ctx context.Context) error
}

// CheckFunc превращает функцию в Checker.
func CheckFunc(name string, fn func(ctx context.Context) error) Checker {
	if fn == nil {
		panic("health: CheckFunc with nil fn")
	}
	return checkFunc{name: name, fn: fn}
}

type checkFunc struct {
	name string
	fn   func(ctx context.Context) error
}

func (c checkFunc) Name() string                    { return c.name }
func (c checkFunc) Check(ctx context.Context) error { return c.fn(ctx) }
