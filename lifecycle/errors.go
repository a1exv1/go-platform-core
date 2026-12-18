package lifecycle

import "errors"

// ErrAlreadyRun — повторный вызов App.Run.
var ErrAlreadyRun = errors.New("lifecycle: Run called twice")

// ErrUnfinished — App.Run вернулся, когда не все [Finisher] сделали работу
// (сигнал, отказ, ошибка запуска). Текст ошибки называет несделанные задачи.
var ErrUnfinished = errors.New("lifecycle: stopped before tasks finished")

// ErrWorkerReturned — функция [Worker] вернула nil до Stop.
var ErrWorkerReturned = errors.New("lifecycle: worker returned before Stop")
