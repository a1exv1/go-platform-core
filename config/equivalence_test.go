package config_test

import (
	"bytes"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/buildinfo"
	"github.com/a1exv1/go-platform-core/config"
	"github.com/a1exv1/go-platform-core/logx"
)

// libConfig — конфиг сервиса из библиотечных конфигов, один под envPrefix.
type libConfig struct {
	Service buildinfo.Config
	Log     logx.Config `envPrefix:"APP_"`
	Limits  limits
}

var errLimit = errors.New("limit too low")

// limits — конфиг со сторожевой ошибкой: её проверяют через errors.Is.
type limits struct {
	Max int `env:"MAX"`
}

func (l limits) Validate() error {
	if l.Max < 0 {
		return errLimit
	}
	return nil
}

// logLine — запись логгера из logx.New без времени: действующие уровень и
// формат видны по выводу.
func logLine(t *testing.T, cfg logx.Config) string {
	t.Helper()
	var buf bytes.Buffer
	l := logx.New(cfg, buildinfo.New(buildinfo.Config{Name: "svc"}), logx.WithWriter(&buf))
	l.Debug("hidden")
	l.Info("shown")
	return regexp.MustCompile(`"time":"[^"]*",`).ReplaceAllString(buf.String(), "")
}

// envMark — метка переменных, которую добавляет только Load.
var envMark = regexp.MustCompile(` ?\(env [A-Z0-9_, ]*\*?\)`)

// paths возвращает пути полей из текста ошибки: часть строки до ": <пакет>:".
// Сравнивается набор путей, а не текст: тексты ошибок — не контракт.
func paths(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var res []string
	for line := range strings.SplitSeq(strings.TrimPrefix(err.Error(), "config: "), "\n") {
		line = envMark.ReplaceAllString(line, "")
		path, _, found := strings.Cut(line, ": ")
		if !found || strings.Contains(path, " ") {
			path = "" // ошибка корня или библиотечный префикс без пути
		}
		if strings.HasSuffix(path, "buildinfo") || strings.HasSuffix(path, "logx") {
			path = ""
		}
		res = append(res, path)
	}
	slices.Sort(res)
	return res
}

func TestLoadAndValidateEquivalentDefaults(t *testing.T) {
	t.Parallel()
	loaded, err := config.Load[libConfig](config.WithEnvironment(map[string]string{"SERVICE_NAME": "svc"}))
	if err != nil {
		t.Fatal(err)
	}
	manual := libConfig{Service: buildinfo.Config{Name: "svc"}}
	if err := config.Validate(&manual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, manual) {
		t.Errorf("Load = %+v, manual = %+v", loaded, manual)
	}
	if a, b := buildinfo.New(loaded.Service).Environment, buildinfo.New(manual.Service).Environment; a != "local" || b != "local" {
		t.Errorf("effective Environment = %q / %q, want local", a, b)
	}
	a, b := logLine(t, loaded.Log), logLine(t, manual.Log)
	if a != b || !strings.HasPrefix(a, `{"level":"INFO","msg":"shown"`) || strings.Count(a, "\n") != 1 {
		t.Errorf("effective logx: Load = %q, manual = %q; want one JSON info record", a, b)
	}
}

func TestLoadAndValidateEquivalentErrors(t *testing.T) {
	t.Parallel()
	_, loadErr := config.Load[libConfig](config.WithEnvironment(map[string]string{"APP_LOG_FORMAT": "xml", "MAX": "-1"}))
	manual := libConfig{Log: logx.Config{Format: "xml"}, Limits: limits{Max: -1}}
	valErr := config.Validate(&manual)
	if loadErr == nil || valErr == nil {
		t.Fatalf("Load = %v, Validate = %v; want both errors", loadErr, valErr)
	}
	if !errors.Is(loadErr, errLimit) || !errors.Is(valErr, errLimit) {
		t.Errorf("errors.Is(errLimit): Load = %v, Validate = %v", loadErr, valErr)
	}
	want := []string{"Limits", "Log", "Service"}
	if got := paths(t, loadErr); !slices.Equal(got, want) {
		t.Errorf("Load paths = %q, want %q (%v)", got, want, loadErr)
	}
	if got := paths(t, valErr); !slices.Equal(got, want) {
		t.Errorf("Validate paths = %q, want %q (%v)", got, want, valErr)
	}
	if !strings.Contains(loadErr.Error(), "(env APP_LOG_FORMAT)") {
		t.Errorf("Load error without env mark: %v", loadErr)
	}
}
