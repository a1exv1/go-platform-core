package buildinfo_test

import (
	"fmt"

	"gitlab.com/platform-go/core/buildinfo"
)

func ExampleNew() {
	info := buildinfo.New(buildinfo.Config{Name: "orders", Environment: "prod"})
	fmt.Println(info.Name, info.Environment)
	// Output: orders prod
}
