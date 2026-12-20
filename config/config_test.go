package config_test

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/buildinfo"
	"github.com/a1exv1/go-platform-core/config"
)

var (
	errInvalid = errors.New("invalid port")
	errHost    = errors.New("invalid host")
	errDeep    = errors.New("invalid deep")
)

type nested struct {
	Host string `env:"HOST" envDefault:"localhost"`
}

func (n nested) Validate() error {
	if n.Host == "bad" {
		return errHost
	}
	return nil
}

type testConfig struct {
	Name     string        `env:"NAME,required"`
	Port     int           `env:"PORT" envDefault:"8080"`
	Password config.Secret `env:"PASSWORD"`
	DB       nested        `envPrefix:"DB_"`
}

func (c testConfig) Validate() error {
	if c.Port == 1 {
		return errInvalid
	}
	return nil
}

type ptrConfig struct {
	Port int `env:"PORT"`
}

func (c *ptrConfig) Validate() error {
	if c.Port == 1 {
		return errInvalid
	}
	return nil
}

type multiRequired struct {
	A    string `env:"A,required"`
	B    string `env:"B,required"`
	Port int    `env:"PORT"`
}

type levelConfig struct {
	Level slog.Level `env:"LEVEL" envDefault:"info"`
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()
	cfg, err := config.Load[testConfig](config.WithEnvironment(map[string]string{"NAME": "svc", "PASSWORD": "p"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "svc" || cfg.Port != 8080 || cfg.DB.Host != "localhost" || cfg.Password.Value() != "p" {
		t.Errorf("Load() = %+v", cfg)
	}
}

func TestLoadRequiredMissing(t *testing.T) {
	t.Parallel()
	_, err := config.Load[testConfig](config.WithEnvironment(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "NAME") {
		t.Fatalf("Load() error = %v, want mention of NAME", err)
	}
}

func TestLoadAllErrorsAtOnce(t *testing.T) {
	t.Parallel()
	_, err := config.Load[multiRequired](config.WithEnvironment(map[string]string{"PORT": "abc"}))
	if err == nil {
		t.Fatal("Load() error = nil")
	}
	for _, want := range []string{`"A"`, `"B"`, "PORT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestLoadPrefix(t *testing.T) {
	t.Parallel()
	cfg, err := config.Load[testConfig](
		config.WithPrefix("APP_"),
		config.WithEnvironment(map[string]string{"APP_NAME": "svc", "APP_PORT": "9000", "PORT": "1"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9000 {
		t.Errorf("Port = %d, want 9000", cfg.Port)
	}
}

func TestLoadCallsValidate(t *testing.T) {
	t.Parallel()
	env := map[string]string{"NAME": "svc", "PORT": "1"}
	_, err := config.Load[testConfig](config.WithEnvironment(env))
	if !errors.Is(err, errInvalid) || !strings.HasPrefix(err.Error(), "config:") {
		t.Errorf("value receiver: Load() error = %v", err)
	}
	_, err = config.Load[ptrConfig](config.WithEnvironment(env))
	if !errors.Is(err, errInvalid) {
		t.Errorf("pointer receiver: Load() error = %v", err)
	}
}

type deep struct {
	Level int `env:"LEVEL"`
}

func (d *deep) Validate() error {
	if d.Level == 1 {
		return errDeep
	}
	return nil
}

type middle struct {
	Deep deep `envPrefix:"DEEP_"`
}

type tree struct {
	DB      nested  `envPrefix:"DB_"`
	Mid     middle  `envPrefix:"MID_"`
	Opt     *nested `envPrefix:"OPT_"`
	private nested  //nolint:unused // проверяет, что Load пропускает неэкспортируемые поля, а не паникует
}

func TestLoadValidatesNested(t *testing.T) {
	t.Parallel()
	_, err := config.Load[tree](config.WithEnvironment(map[string]string{"DB_HOST": "bad", "MID_DEEP_LEVEL": "1"}))
	if !errors.Is(err, errHost) {
		t.Errorf("value receiver in nested struct: Load() error = %v, want %v", err, errHost)
	}
	if !errors.Is(err, errDeep) {
		t.Errorf("pointer receiver two levels deep: Load() error = %v, want %v", err, errDeep)
	}
	if err != nil && !strings.HasPrefix(err.Error(), "config:") {
		t.Errorf("Load() error = %q, want prefix config:", err)
	}
}

func TestLoadValidatesRootAndNested(t *testing.T) {
	t.Parallel()
	_, err := config.Load[testConfig](config.WithEnvironment(map[string]string{"NAME": "svc", "PORT": "1", "DB_HOST": "bad"}))
	if !errors.Is(err, errInvalid) || !errors.Is(err, errHost) {
		t.Errorf("Load() error = %v, want both %v and %v", err, errInvalid, errHost)
	}
}

func TestLoadNestedValidOK(t *testing.T) {
	t.Parallel()
	if _, err := config.Load[tree](config.WithEnvironment(map[string]string{})); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
}

type serviceConfig struct {
	Service buildinfo.Config
}

func TestLoadEmptyServiceName(t *testing.T) {
	t.Parallel()
	_, err := config.Load[serviceConfig](config.WithEnvironment(map[string]string{"SERVICE_NAME": ""}))
	if err == nil || !strings.Contains(err.Error(), "Service (env SERVICE_NAME): buildinfo: Name is required") {
		t.Fatalf("Load() error = %v, want SERVICE_NAME required", err)
	}
}

type portPair struct {
	DB struct {
		Port int `env:"PORT"`
	} `envPrefix:"DB_"`
	Cache struct {
		Port int `env:"PORT"`
	} `envPrefix:"CACHE_"`
}

func TestLoadParseErrorNamesOnlyBadVar(t *testing.T) {
	t.Parallel()
	_, err := config.Load[portPair](config.WithEnvironment(map[string]string{"DB_PORT": "abc", "CACHE_PORT": "1"}))
	if err == nil || !strings.Contains(err.Error(), "DB_PORT") {
		t.Fatalf("Load() error = %v, want mention of DB_PORT", err)
	}
	if strings.Contains(err.Error(), "CACHE_PORT") {
		t.Errorf("Load() error = %q names CACHE_PORT, which is valid", err)
	}
}

func TestLoadParseErrorNamesAllBadVars(t *testing.T) {
	t.Parallel()
	_, err := config.Load[portPair](config.WithEnvironment(map[string]string{"DB_PORT": "abc", "CACHE_PORT": "xyz"}))
	for _, want := range []string{"DB_PORT", "CACHE_PORT"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Load() error = %v, want mention of %s", err, want)
		}
	}
}

func TestLoadInvalidLevel(t *testing.T) {
	t.Parallel()
	_, err := config.Load[levelConfig](config.WithEnvironment(map[string]string{"LEVEL": "loud"}))
	if err == nil || !strings.Contains(err.Error(), "LEVEL") {
		t.Fatalf("Load() error = %v, want mention of LEVEL", err)
	}
}
