// Package archtest проверяет направление импортов между пакетами core
// и путь, которым в модуль попадает gRPC (ADR 0002).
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

// allowedCore — какие пакеты core может (транзитивно) импортировать пакет.
// Пакеты, которых нет в таблице, не должны импортировать пакеты core.
var allowedCore = map[string][]string{
	"logx":  {"buildinfo"},
	"otelx": {"buildinfo"},
}

// grpcImporterPrefixes — кто вправе импортировать gRPC внутри графа otelx.
var grpcImporterPrefixes = []string{
	"google.golang.org/grpc",
	"github.com/grpc-ecosystem/",
	"google.golang.org/genproto/",
	"go.opentelemetry.io/proto/otlp/",
	// Только HTTP-экспортёр: префикс otlptrace/ пропустил бы и otlptracegrpc.
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/", // internal/otlpconfig
}

type pkg struct {
	ImportPath string
	Imports    []string
	Deps       []string
	Standard   bool
}

// goList выполняет go list один раз на все тесты пакета.
var goList = sync.OnceValues(func() (map[string]pkg, error) {
	cmd := exec.Command("go", "list", "-deps", "-json", module+"/...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}
	pkgs := map[string]pkg{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode go list: %w", err)
		}
		pkgs[p.ImportPath] = p
	}
	return pkgs, nil
})

func listPackages(t *testing.T) map[string]pkg {
	t.Helper()
	pkgs, err := goList()
	if err != nil {
		t.Fatal(err)
	}
	return pkgs
}

// corePackages возвращает публичные пакеты модуля (без internal) по короткому имени.
func corePackages(pkgs map[string]pkg) map[string]pkg {
	res := map[string]pkg{}
	for path, p := range pkgs {
		rel, ok := strings.CutPrefix(path, module+"/")
		if !ok || strings.HasPrefix(rel, "internal/") {
			continue
		}
		res[rel] = p
	}
	return res
}

func TestImportDirection(t *testing.T) {
	t.Parallel()
	for name, p := range corePackages(listPackages(t)) {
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

func TestNoGRPCOutsideOTelx(t *testing.T) {
	t.Parallel()
	for name, p := range corePackages(listPackages(t)) {
		if name == "otelx" {
			continue
		}
		for _, dep := range p.Deps {
			if strings.HasPrefix(dep, "google.golang.org/grpc") {
				t.Errorf("%s транзитивно зависит от %s", name, dep)
			}
		}
	}
}

func TestGRPCOnlyViaOTLPTrace(t *testing.T) {
	t.Parallel()
	pkgs := listPackages(t)
	otelx, ok := pkgs[module+"/otelx"]
	if !ok {
		t.Fatalf("пакет %s/otelx не найден: проверка gRPC не выполнена", module)
	}
	for _, dep := range otelx.Deps {
		p := pkgs[dep]
		importsGRPC := slices.ContainsFunc(p.Imports, func(imp string) bool {
			return strings.HasPrefix(imp, "google.golang.org/grpc")
		})
		if !importsGRPC {
			continue
		}
		allowed := slices.ContainsFunc(grpcImporterPrefixes, func(prefix string) bool {
			return strings.HasPrefix(dep, prefix)
		})
		if !allowed {
			t.Errorf("%s импортирует gRPC: разрешено только через otlptracehttp (ADR 0002)", dep)
		}
	}
}
