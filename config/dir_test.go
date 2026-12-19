package config_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/config"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadDirFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "DB_PASSWORD"), "p@ss\n")
	writeFile(t, filepath.Join(dir, "token-file"), "  raw value ")
	writeFile(t, filepath.Join(dir, "EMPTY"), "")
	got, err := config.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"DB_PASSWORD": "p@ss", "token-file": "  raw value ", "EMPTY": ""}
	if !maps.Equal(got, want) {
		t.Errorf("ReadDir() = %q, want %q", got, want)
	}
}

func TestReadDirTrailingNewline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "LF"), "v\n")
	writeFile(t, filepath.Join(dir, "CRLF"), "v\r\n")
	writeFile(t, filepath.Join(dir, "TWO"), "v\n\n")
	writeFile(t, filepath.Join(dir, "CR"), "v\r")
	writeFile(t, filepath.Join(dir, "INNER"), "a\nb\n")
	got, err := config.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"LF": "v", "CRLF": "v", "TWO": "v\n", "CR": "v\r", "INNER": "a\nb"}
	if !maps.Equal(got, want) {
		t.Errorf("ReadDir() = %q, want %q", got, want)
	}
}

// TestReadDirKubernetesVolume воспроизводит раскладку тома секрета:
// файлы — ссылки через ..data на каталог с отметкой времени.
func TestReadDirKubernetesVolume(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ts := filepath.Join(dir, "..2026_12_19_10_00_00.123456789")
	if err := os.Mkdir(ts, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(ts, "APP_PASSWORD"), "s3cret\n")
	writeFile(t, filepath.Join(ts, "APP_USER"), "orders")
	mustSymlink(t, filepath.Base(ts), filepath.Join(dir, "..data"))
	mustSymlink(t, "..data/APP_PASSWORD", filepath.Join(dir, "APP_PASSWORD"))
	mustSymlink(t, "..data/APP_USER", filepath.Join(dir, "APP_USER"))
	got, err := config.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"APP_PASSWORD": "s3cret", "APP_USER": "orders"}
	if !maps.Equal(got, want) {
		t.Errorf("ReadDir() = %q, want %q", got, want)
	}
}

func TestReadDirSkipsDirsAndDotFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "SUB"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "SUB", "INNER"), "x")
	mustSymlink(t, "SUB", filepath.Join(dir, "LINK_TO_DIR"))
	writeFile(t, filepath.Join(dir, ".hidden"), "x")
	writeFile(t, filepath.Join(dir, "A"), "a")
	got, err := config.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"A": "a"}; !maps.Equal(got, want) {
		t.Errorf("ReadDir() = %q, want %q", got, want)
	}
}

func TestReadDirTooLarge(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "OK"), strings.Repeat("a", 1<<20))
	writeFile(t, filepath.Join(dir, "BIG"), strings.Repeat("zz-secret", 1<<20/9+1))
	_, err := config.ReadDir(dir)
	if err == nil || !strings.Contains(err.Error(), "BIG") {
		t.Fatalf("ReadDir() error = %v, want error naming BIG", err)
	}
	if strings.Contains(err.Error(), "OK") || strings.Contains(err.Error(), "zz-secret") {
		t.Errorf("ReadDir() error = %v, want only BIG without content", err)
	}
}

func TestReadDirMissing(t *testing.T) {
	t.Parallel()
	_, err := config.ReadDir(filepath.Join(t.TempDir(), "nope"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadDir() error = %v, want fs.ErrNotExist", err)
	}
}

func TestReadDirEmpty(t *testing.T) {
	t.Parallel()
	got, err := config.ReadDir(t.TempDir())
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("ReadDir() = %v, %v, want empty non-nil map", got, err)
	}
}

func TestReadDirBrokenLink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mustSymlink(t, "missing", filepath.Join(dir, "BROKEN"))
	_, err := config.ReadDir(dir)
	if err == nil || !strings.Contains(err.Error(), "BROKEN") {
		t.Fatalf("ReadDir() error = %v, want error naming BROKEN", err)
	}
}

func TestReadDirWithLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "NAME"), "svc\n")
	writeFile(t, filepath.Join(dir, "PASSWORD"), "s3cret\n")
	values, err := config.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load[valuesConfig](config.WithEnvironment(map[string]string{}), config.WithValues(values))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "svc" || cfg.Password.Value() != "s3cret" {
		t.Errorf("Load() = %+v", cfg)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
}
