package config_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/a1exv1/go-platform-core/config"
)

// badText — пользовательский тип, ошибка UnmarshalText которого содержит значение.
type badText struct{}

func (*badText) UnmarshalText(b []byte) error { return fmt.Errorf("bad text %q", b) }

type maskConfig struct {
	N int               `env:"N"`
	D time.Duration     `env:"D"`
	U url.URL           `env:"U"`
	M map[string]string `env:"M"`
	S []int             `env:"S"`
	L badText           `env:"L"`
	F string            `env:"F,file"`
}

// maskValues — значения, которые не разбираются; каждое содержит маркер.
var maskValues = map[string]string{
	"APP_N": "zz-secret-n",
	"APP_D": "zz-secret-d",
	"APP_U": "http://zz-secret-u:%zz",
	"APP_M": "zz-secret-m",
	"APP_S": "1,zz-secret-s",
	"APP_L": "zz-secret-l",
	"APP_F": "/nonexistent/zz-secret-f",
}

func TestLoadErrorsHideValues(t *testing.T) {
	for name, opts := range map[string][]config.Option{
		"environment": {config.WithEnvironment(maskValues)},
		"values": {
			config.WithEnvironment(map[string]string{}),
			config.WithValues(maskValues),
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := config.Load[maskConfig](append(opts, config.WithPrefix("APP_"))...)
			if err == nil {
				t.Fatal("Load() error = nil, want parse errors")
			}
			for _, s := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
				if strings.Contains(s, "zz-secret") {
					t.Errorf("value leaked: %s", s)
				}
			}
			assertNoLeakInChain(t, err)
			for _, key := range []string{"APP_N", "APP_D", "APP_U", "APP_M", "APP_S", "APP_L", "APP_F"} {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("Load() error does not name %s:\n%s", key, err)
				}
			}
		})
	}
}

// TestLoadParseErrorGolden фиксирует форму: переменная, поле, тип.
func TestLoadParseErrorGolden(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Timeout time.Duration `env:"TIMEOUT"`
	}
	_, err := config.Load[cfg](
		config.WithPrefix("APP_"),
		config.WithEnvironment(map[string]string{}),
		config.WithValues(map[string]string{"APP_TIMEOUT": "soon"}),
	)
	const want = `config: APP_TIMEOUT: parse error on field "Timeout" of type "time.Duration"`
	if err == nil || err.Error() != want {
		t.Errorf("Load() error = %v\nwant %s", err, want)
	}
}

// TestLoadErrorsWithoutValueUntouched: ошибки без значения остаются как были.
func TestLoadErrorsWithoutValueUntouched(t *testing.T) {
	t.Parallel()
	type cfg struct {
		A string `env:"A,required"`
		B string `env:"B,notEmpty"`
	}
	_, err := config.Load[cfg](config.WithEnvironment(map[string]string{"B": ""}))
	if err == nil {
		t.Fatal("Load() error = nil")
	}
	for _, want := range []string{`required environment variable "A" is not set`, `environment variable "B" should not be empty`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Load() error = %q, want %q", err, want)
		}
	}
}

// assertNoLeakInChain обходит всю цепочку ошибок: значение не должно быть
// доступно и через errors.As или Unwrap.
func assertNoLeakInChain(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if strings.Contains(err.Error(), "zz-secret") {
		t.Errorf("value reachable in chain: %T: %v", err, err)
	}
	switch u := err.(type) { //nolint:errorlint // нужен обход цепочки
	case interface{ Unwrap() []error }:
		for _, e := range u.Unwrap() {
			assertNoLeakInChain(t, e)
		}
	case interface{ Unwrap() error }:
		assertNoLeakInChain(t, u.Unwrap())
	}
}
