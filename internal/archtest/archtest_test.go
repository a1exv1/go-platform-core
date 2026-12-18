// Package archtest проверяет граф зависимостей core: направление импортов
// между пакетами ядра и отсутствие технологий (gRPC, protobuf, SDK и
// экспортёров OpenTelemetry, клиента Prometheus, модулей платформы) в графе
// пакетов, включая тесты, и в графе модулей (ADR 0014).
package archtest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
)

const module = "github.com/a1exv1/go-platform-core"

// corePackageNames — публичные пакеты ядра. Если пакета нет, тесты падают:
// иначе переименование молча сузило бы проверку.
var corePackageNames = []string{"buildinfo", "config", "health", "lifecycle", "logx"}

// allowedCore — какие пакеты core может (транзитивно) импортировать пакет.
// Пакеты, которых нет в таблице, не должны импортировать пакеты core.
var allowedCore = map[string][]string{
	"logx": {"buildinfo"},
}

// forbiddenPrefixes — пути пакетов и модулей, которых нет в графе ядра.
// Технологии живут в своих модулях (otelx, httpserver, pg), ядро от них не зависит.
var forbiddenPrefixes = []string{
	"google.golang.org/grpc",
	"google.golang.org/protobuf",
	"google.golang.org/genproto",
	"github.com/grpc-ecosystem/",
	"go.opentelemetry.io/otel/sdk",
	"go.opentelemetry.io/otel/exporters/",
	"go.opentelemetry.io/contrib/",
	"go.opentelemetry.io/proto/",
	"github.com/prometheus/",
	"github.com/a1exv1/go-platform-",
}

// forbidden сообщает, запрещён ли путь пакета или модуля. Сам core разрешён.
func forbidden(path string) bool {
	if path == module || strings.HasPrefix(path, module+"/") {
		return false
	}
	return slices.ContainsFunc(forbiddenPrefixes, func(prefix string) bool {
		return strings.HasPrefix(path, prefix)
	})
}

type pkg struct {
	ImportPath string
	ForTest    string
	Deps       []string
}

type mod struct {
	Path string
}

// decodeAll разбирает поток JSON-объектов go list.
func decodeAll[T any](out []byte) ([]T, error) {
	var res []T
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var v T
		if err := dec.Decode(&v); errors.Is(err, io.EOF) {
			return res, nil
		} else if err != nil {
			return nil, fmt.Errorf("decode go list: %w", err)
		}
		res = append(res, v)
	}
}

func goList(args ...string) ([]byte, error) {
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list %s: %w\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

// packages выполняет go list один раз на все тесты пакета. С -test в список
// попадают и тестовые варианты пакетов: тест, импортирующий технологию,
// тоже тянет её в go.sum потребителя.
var packages = sync.OnceValues(func() ([]pkg, error) {
	out, err := goList("-deps", "-test", "-json=ImportPath,ForTest,Deps", module+"/...")
	if err != nil {
		return nil, err
	}
	return decodeAll[pkg](out)
})

var modules = sync.OnceValues(func() ([]mod, error) {
	out, err := goList("-m", "-json=Path", "all")
	if err != nil {
		return nil, err
	}
	return decodeAll[mod](out)
})

func listPackages(t *testing.T) []pkg {
	t.Helper()
	pkgs, err := packages()
	if err != nil {
		t.Fatal(err)
	}
	return pkgs
}

// corePackages возвращает публичные пакеты модуля (без internal и тестовых
// вариантов) по короткому имени.
func corePackages(t *testing.T) map[string]pkg {
	t.Helper()
	res := map[string]pkg{}
	for _, p := range listPackages(t) {
		rel, ok := strings.CutPrefix(p.ImportPath, module+"/")
		// Тестовые варианты: "pkg [pkg.test]" (ForTest) и сгенерированный main "pkg.test".
		if !ok || p.ForTest != "" || strings.HasSuffix(rel, ".test") || strings.HasPrefix(rel, "internal/") {
			continue
		}
		res[rel] = p
	}
	return res
}

func TestCorePackagesPresent(t *testing.T) {
	t.Parallel()
	pkgs := corePackages(t)
	for _, name := range corePackageNames {
		if _, ok := pkgs[name]; !ok {
			t.Errorf("пакет %s/%s не найден: проверки графа для него не выполнены", module, name)
		}
	}
	for name := range pkgs {
		if !slices.Contains(corePackageNames, name) {
			t.Errorf("новый пакет %s: добавьте его в corePackageNames и в правила направления импортов", name)
		}
	}
}

func TestImportDirection(t *testing.T) {
	t.Parallel()
	for name, p := range corePackages(t) {
		for _, dep := range p.Deps {
			rel, ok := strings.CutPrefix(dep, module+"/")
			if !ok || strings.HasPrefix(rel, "internal/") || rel == name {
				continue
			}
			if !slices.Contains(allowedCore[name], rel) {
				t.Errorf("%s импортирует %s: не разрешено направлением импортов", name, rel)
			}
		}
	}
}

func TestNoForbiddenPackages(t *testing.T) {
	t.Parallel()
	for _, p := range listPackages(t) {
		if p.ImportPath != module && !strings.HasPrefix(p.ImportPath, module+"/") {
			continue
		}
		for _, dep := range p.Deps {
			if forbidden(dep) {
				t.Errorf("%s транзитивно зависит от %s", p.ImportPath, dep)
			}
		}
	}
}

// allowedModules — весь граф модулей core (go list -m all, ADR 0014):
// прямые требования caarlos0/env и otel/trace и то, что требуют их go.mod.
// Новый модуль роняет тест: его появление решается явно.
var allowedModules = []string{
	"github.com/caarlos0/env/v11",
	"github.com/cespare/xxhash/v2",
	"github.com/go-logr/logr",
	"github.com/go-logr/stdr",
	"github.com/google/go-cmp",
	"github.com/stretchr/testify",
	"go.opentelemetry.io/auto/sdk",
	"go.opentelemetry.io/otel",
	"go.opentelemetry.io/otel/log",
	"go.opentelemetry.io/otel/metric",
	"go.opentelemetry.io/otel/trace",
	"go.yaml.in/yaml/v3",
}

// TestModuleGraph проверяет граф модулей: требования go.mod ядра становятся
// минимальными версиями для каждого потребителя (MVS), даже если пакет,
// которому они нужны, потребитель не импортирует.
func TestModuleGraph(t *testing.T) {
	t.Parallel()
	mods, err := modules()
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) == 0 || mods[0].Path != module {
		t.Fatalf("go list -m all: главный модуль не %s", module)
	}
	for _, m := range mods[1:] {
		switch {
		case forbidden(m.Path):
			t.Errorf("в графе модулей core есть запрещённый %s", m.Path)
		case !slices.Contains(allowedModules, m.Path):
			t.Errorf("в графе модулей core новый модуль %s: добавьте в allowedModules с обоснованием в ADR", m.Path)
		}
	}
}
