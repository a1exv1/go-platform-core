package buildinfo_test

import (
	"fmt"

	"github.com/a1exv1/go-platform-core/buildinfo"
)

func ExampleNew() {
	info := buildinfo.New(buildinfo.Config{Name: "orders", Environment: "prod"})
	fmt.Println(info.Name, info.Environment)
	// Output: orders prod
}
