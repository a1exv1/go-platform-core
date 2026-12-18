package config_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/config"
)

type withSecret struct {
	User     string
	Password config.Secret
}

func TestSecretNotLeaked(t *testing.T) {
	t.Parallel()
	s := config.NewSecret("p@ss")
	v := withSecret{User: "u", Password: s}

	var outputs []string
	for _, format := range []string{"%s", "%v", "%+v", "%#v"} {
		outputs = append(outputs, fmt.Sprintf(format, s), fmt.Sprintf(format, v), fmt.Sprintf(format, &v))
	}
	js, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	outputs = append(outputs, string(js))

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("m", "secret", s, "cfg", v)
	outputs = append(outputs, buf.String())

	for _, out := range outputs {
		if strings.Contains(out, "p@ss") {
			t.Errorf("secret leaked: %s", out)
		}
		if !strings.Contains(out, "***") {
			t.Errorf("no mask in: %s", out)
		}
	}
}

type hiddenSecret struct {
	user   string
	secret config.Secret
}

func TestSecretNotLeakedFromUnexportedField(t *testing.T) {
	t.Parallel()
	v := hiddenSecret{user: "u", secret: config.NewSecret("p@ss")}

	var outputs []string
	for _, format := range []string{"%v", "%+v", "%#v"} {
		outputs = append(outputs, fmt.Sprintf(format, v), fmt.Sprintf(format, &v))
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("m", "cfg", v)
	outputs = append(outputs, buf.String())

	for _, out := range outputs {
		if strings.Contains(out, "p@ss") {
			t.Errorf("secret leaked: %s", out)
		}
	}
}

func TestSecretValue(t *testing.T) {
	t.Parallel()
	if got := config.NewSecret("p@ss").Value(); got != "p@ss" {
		t.Errorf("Value() = %q", got)
	}
	var zero config.Secret
	if got := zero.Value(); got != "" {
		t.Errorf("zero Value() = %q, want empty", got)
	}
}

func TestSecretFromEnv(t *testing.T) {
	t.Parallel()
	type cfg struct {
		Password config.Secret `env:"PASSWORD,required"`
		Token    config.Secret `env:"TOKEN" envDefault:"dflt"`
	}
	c, err := config.Load[cfg](config.WithEnvironment(map[string]string{"PASSWORD": "p@ss"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Password.Value() != "p@ss" || c.Token.Value() != "dflt" {
		t.Errorf("Load() = %q, %q", c.Password.Value(), c.Token.Value())
	}
}
