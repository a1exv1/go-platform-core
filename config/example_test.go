package config_test

import (
	"fmt"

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
