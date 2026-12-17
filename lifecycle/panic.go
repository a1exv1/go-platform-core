package lifecycle

import (
	"fmt"
	"runtime/debug"
)

// catchPanic превращает панику в ошибку со стеком. Вызывается только как
// defer catchPanic(&err): иначе recover не сработает.
//
// Паника в Stop, выполняемом в отдельной горутине, иначе убила бы процесс
// сразу: без остановки остальных компонентов и без отложенного сброса
// телеметрии в run(). Паника в Start иначе оставила бы запущенное без отката.
func catchPanic(err *error) {
	if p := recover(); p != nil {
		*err = fmt.Errorf("panicked: %v\n\n%s", p, debug.Stack())
	}
}
