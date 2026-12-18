package logx_test

import (
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-core/logx"
)

// LOG_SOURCE=true указывает на вызывающего, а не на обёртку logx.
func TestSourcePointsToCaller(t *testing.T) {
	t.Parallel()
	for _, group := range []bool{false, true} {
		l, buf := newJSON(t, logx.Config{Source: true})
		if group {
			l = l.WithGroup("g") // путь с пересборкой записи
		}
		l.InfoContext(t.Context(), "m")
		src, _ := decode(t, buf)["source"].(map[string]any)
		file, _ := src["file"].(string)
		if !strings.HasSuffix(file, "logx/source_test.go") {
			t.Errorf("group=%v: source file = %q, want this test file", group, file)
		}
	}
}
