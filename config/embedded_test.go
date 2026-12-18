package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/config"
)

type EmbeddedPart struct {
	Name string `env:"NAME"`
}

func (p EmbeddedPart) Validate() error {
	if p.Name == "" {
		return errors.New("NAME is empty")
	}
	return nil
}

// Validate встроенной структуры поднимается во внешнюю: вызываться он должен один раз.
type withEmbedded struct {
	EmbeddedPart
	Port int `env:"PORT" envDefault:"8080"`
}

func TestEmbeddedValidateCalledOnce(t *testing.T) {
	t.Parallel()
	_, err := config.Load[withEmbedded](config.WithEnvironment(map[string]string{}))
	if err == nil {
		t.Fatal("Load() error = nil")
	}
	if n := strings.Count(err.Error(), "NAME is empty"); n != 1 {
		t.Errorf("error repeated %d times: %q", n, err)
	}
}
