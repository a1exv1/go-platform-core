package config_test

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/config"
)

type valuesConfig struct {
	Name     string        `env:"NAME,required"`
	Port     int           `env:"PORT"`
	Password config.Secret `env:"PASSWORD"`
	DB       nested        `envPrefix:"DB_"`
}

func TestWithValuesOverridesProcessEnv(t *testing.T) {
	t.Setenv("CFGV_NAME", "from-env")
	t.Setenv("CFGV_PORT", "1000")
	cfg, err := config.Load[valuesConfig](
		config.WithPrefix("CFGV_"),
		config.WithValues(map[string]string{"CFGV_PORT": "2000", "CFGV_PASSWORD": "p"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "from-env" || cfg.Port != 2000 || cfg.Password.Value() != "p" {
		t.Errorf("Load() = %+v, want Name from env, Port and Password from values", cfg)
	}
}

func TestWithValuesLaterWins(t *testing.T) {
	t.Parallel()
	cfg, err := config.Load[valuesConfig](
		config.WithEnvironment(map[string]string{"NAME": "env", "PORT": "1"}),
		config.WithValues(map[string]string{"NAME": "first", "PORT": "2"}),
		config.WithValues(map[string]string{"PORT": "3"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "first" || cfg.Port != 3 {
		t.Errorf("Load() = %+v, want Name=first Port=3", cfg)
	}
}

func TestWithEnvironmentIsBottomLayerInAnyOrder(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string][]config.Option{
		"environment first": {
			config.WithEnvironment(map[string]string{"NAME": "env", "PORT": "1"}),
			config.WithValues(map[string]string{"PORT": "2"}),
		},
		"environment last": {
			config.WithValues(map[string]string{"PORT": "2"}),
			config.WithEnvironment(map[string]string{"NAME": "env", "PORT": "1"}),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, err := config.Load[valuesConfig](opts...)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Name != "env" || cfg.Port != 2 {
				t.Errorf("Load() = %+v, want Name=env Port=2", cfg)
			}
		})
	}
}

func TestWithValuesPrefixes(t *testing.T) {
	t.Parallel()
	cfg, err := config.Load[valuesConfig](
		config.WithPrefix("APP_"),
		config.WithEnvironment(map[string]string{}),
		config.WithValues(map[string]string{"APP_NAME": "svc", "APP_DB_HOST": "db", "NAME": "no-prefix"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "svc" || cfg.DB.Host != "db" {
		t.Errorf("Load() = %+v, want Name=svc DB.Host=db", cfg)
	}
}

func TestWithValuesEmptyValueIsSet(t *testing.T) {
	t.Parallel()
	_, err := config.Load[valuesConfig](
		config.WithEnvironment(map[string]string{}),
		config.WithValues(map[string]string{"NAME": ""}),
	)
	if err != nil {
		t.Fatalf("Load() error = %v, want NAME=\"\" to pass required", err)
	}
}

func TestWithValuesCallerMapUntouched(t *testing.T) {
	t.Parallel()
	env := map[string]string{"NAME": "env"}
	values := map[string]string{"PORT": "2"}
	wantEnv, wantValues := maps.Clone(env), maps.Clone(values)
	opt := config.WithValues(values)
	values["PORT"] = "bad" // изменение после опции не должно попасть в Load
	cfg, err := config.Load[valuesConfig](config.WithEnvironment(env), opt)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 2 {
		t.Errorf("Port = %d, want 2: опция должна копировать карту", cfg.Port)
	}
	values["PORT"] = "2"
	if !maps.Equal(env, wantEnv) || !maps.Equal(values, wantValues) {
		t.Errorf("caller maps changed: env=%v values=%v", env, values)
	}
}

func TestWithValuesParseErrorNamesVar(t *testing.T) {
	// Окружение процесса задаёт ту же переменную с хорошим значением: ошибка
	// обязана смотреть в итоговый набор, а не в окружение.
	t.Setenv("CFGV_PORT", "1000")
	_, err := config.Load[valuesConfig](
		config.WithPrefix("CFGV_"),
		config.WithValues(map[string]string{"CFGV_NAME": "svc", "CFGV_PORT": "x", "CFGV_PASSWORD": "s3cret"}),
	)
	if err == nil {
		t.Fatal("Load() error = nil, want parse error")
	}
	if !strings.Contains(err.Error(), "CFGV_PORT:") {
		t.Errorf("Load() error = %q, want CFGV_PORT named", err)
	}
	for _, s := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
		if strings.Contains(s, "s3cret") {
			t.Errorf("secret leaked: %s", s)
		}
	}
}

func TestWithValuesNestedValidate(t *testing.T) {
	t.Parallel()
	_, err := config.Load[valuesConfig](
		config.WithEnvironment(map[string]string{"NAME": "svc"}),
		config.WithValues(map[string]string{"DB_HOST": "bad"}),
	)
	if !errors.Is(err, errHost) {
		t.Fatalf("Load() error = %v, want errHost", err)
	}
}
