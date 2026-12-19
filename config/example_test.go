package config_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/a1exv1/go-platform-core/config"
)

func ExampleLoad() {
	type Config struct {
		Addr     string        `env:"ADDR" envDefault:":8080"`
		Password config.Secret `env:"PASSWORD,required"`
	}
	cfg, err := config.Load[Config](
		config.WithPrefix("HTTP_"),
		config.WithEnvironment(map[string]string{"HTTP_PASSWORD": "s3cret"}),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(cfg.Addr, cfg.Password)
	// Output: :8080 ***
}

func ExampleSecret() {
	s := config.NewSecret("s3cret")
	fmt.Println(s, len(s.Value()))
	// Output: *** 6
}

func ExampleReadDir() {
	type Config struct {
		User     string        `env:"DB_USER,required"`
		Password config.Secret `env:"DB_PASSWORD,required"`
	}
	// Каталог с файлами-значениями, например том секрета Kubernetes.
	dir, err := os.MkdirTemp("", "secrets")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	_ = os.WriteFile(filepath.Join(dir, "DB_USER"), []byte("orders\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "DB_PASSWORD"), []byte("s3cret\n"), 0o600)

	values, err := config.ReadDir(dir)
	if err != nil {
		fmt.Println(err)
		return
	}
	cfg, err := config.Load[Config](config.WithValues(values))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(cfg.User, cfg.Password, len(cfg.Password.Value()))
	// Output: orders *** 6
}
