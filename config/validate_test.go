package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/config"
)

var (
	errLeafA = errors.New("bad a")
	errLeafB = errors.New("bad b")
	errRoot  = errors.New("bad root")
)

type leaf struct {
	Errs []error
	Log  *[]string
}

func (l leaf) Validate() error {
	if l.Log != nil {
		*l.Log = append(*l.Log, "leaf")
	}
	return errors.Join(l.Errs...)
}

type debugGroup struct {
	Debug leaf
}

type pathRoot struct {
	Server debugGroup
	Bad    bool
	Log    *[]string
}

func (r pathRoot) Validate() error {
	if r.Log != nil {
		*r.Log = append(*r.Log, "root")
	}
	if r.Bad {
		return errRoot
	}
	return nil
}

func TestValidateNil(t *testing.T) {
	t.Parallel()
	err := config.Validate[pathRoot](nil)
	if err == nil || !strings.Contains(err.Error(), "nil") {
		t.Fatalf("Validate(nil) = %v, want nil config error", err)
	}
}

func TestValidateNotStruct(t *testing.T) {
	t.Parallel()
	x := 1
	if err := config.Validate(&x); err == nil {
		t.Fatal("Validate(*int) = nil, want error")
	}
}

type withNilPtr struct {
	Inner *nested
}

func TestValidateNestedNilPointerSkipped(t *testing.T) {
	t.Parallel()
	if err := config.Validate(&withNilPtr{}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	cfg := withNilPtr{Inner: &nested{Host: "bad"}}
	if err := config.Validate(&cfg); !errors.Is(err, errHost) {
		t.Fatalf("Validate() = %v, want errHost", err)
	}
}

func TestValidateEmbeddedOnce(t *testing.T) {
	t.Parallel()
	err := config.Validate(&withEmbedded{})
	if err == nil {
		t.Fatal("Validate() = nil")
	}
	if n := strings.Count(err.Error(), "NAME is empty"); n != 1 {
		t.Errorf("error repeated %d times: %q", n, err)
	}
}

func TestValidateOrder(t *testing.T) {
	t.Parallel()
	var log []string
	cfg := pathRoot{Log: &log, Server: debugGroup{Debug: leaf{Log: &log}}}
	if err := config.Validate(&cfg); err != nil {
		t.Fatal(err)
	}
	if strings.Join(log, ",") != "leaf,root" {
		t.Errorf("order = %v, want leaf,root", log)
	}
}

func TestValidatePointerReceiver(t *testing.T) {
	t.Parallel()
	cfg := ptrConfig{Port: 1}
	if err := config.Validate(&cfg); !errors.Is(err, errInvalid) {
		t.Fatalf("Validate() = %v, want errInvalid", err)
	}
}

func TestValidatePath(t *testing.T) {
	t.Parallel()
	cfg := pathRoot{Bad: true, Server: debugGroup{Debug: leaf{Errs: []error{errLeafA, errLeafB}}}}
	err := config.Validate(&cfg)
	for _, want := range []error{errLeafA, errLeafB, errRoot} {
		if !errors.Is(err, want) {
			t.Errorf("errors.Is(%v) = false", want)
		}
	}
	text := err.Error()
	if n := strings.Count(text, "Server.Debug: "); n != 2 {
		t.Errorf("path repeated %d times, want 2: %q", n, text)
	}
	if strings.Contains(text, "Server: Debug") || strings.Contains(text, ": bad root") {
		t.Errorf("unexpected wrapping: %q", text)
	}
	if strings.Contains(text, "env") {
		t.Errorf("Validate must not mention env: %q", text)
	}
}

type embeddedNoValidate struct {
	EmbeddedPart
}

func TestValidateEmbeddedNotInPath(t *testing.T) {
	t.Parallel()
	err := config.Validate(&embeddedNoValidate{})
	if err == nil || err.Error() != "NAME is empty" {
		t.Fatalf("Validate() = %q, want bare embedded error", err)
	}
}

func TestValidateGolden(t *testing.T) {
	t.Parallel()
	cfg := pathRoot{Server: debugGroup{Debug: leaf{Errs: []error{errLeafA}}}}
	if got, want := config.Validate(&cfg).Error(), "Server.Debug: bad a"; got != want {
		t.Errorf("Validate() = %q, want %q", got, want)
	}
}

type loadLeaf struct {
	Format string `env:"FORMAT"`
}

func (l loadLeaf) Validate() error {
	if l.Format == "xml" {
		return errors.New("bad format")
	}
	return nil
}

type loadRoot struct {
	Name string   `env:"NAME"`
	Log  loadLeaf `envPrefix:"LOG_"`
}

func (r loadRoot) Validate() error {
	if r.Name == "" {
		return errors.New("Name is required")
	}
	return nil
}

func TestLoadGoldenEnvMark(t *testing.T) {
	t.Parallel()
	_, err := config.Load[loadRoot](config.WithPrefix("APP_"),
		config.WithEnvironment(map[string]string{"APP_LOG_FORMAT": "xml"}))
	want := "config: Log (env APP_LOG_*): bad format\n(env APP_NAME): Name is required"
	if err == nil || err.Error() != want {
		t.Fatalf("Load() = %q, want %q", err, want)
	}
}

func TestLoadNoMarkWithoutPrefix(t *testing.T) {
	t.Parallel()
	type root struct {
		Log loadLeaf
	}
	_, err := config.Load[root](config.WithEnvironment(map[string]string{"FORMAT": "xml"}))
	if err == nil || err.Error() != "config: Log: bad format" {
		t.Fatalf("Load() = %q", err)
	}
}
