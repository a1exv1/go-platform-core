package lifecycle

import "sync"

// failure — отказ компонента из Failer.Failed().
type failure struct {
	name string
	err  error
}

// watcher следит за каналами Failed() запущенных компонентов и пересылает
// отказы в общий канал. Его горутины завершаются вместе с Run (close),
// а не по закрытию каналов компонентов.
//
// Общий канал буферизован на число компонентов: каждый наблюдатель
// отправляет не более одного отказа и никогда не блокируется, поэтому
// после close все отказы гарантированно лежат в буфере.
type watcher struct {
	failures chan failure
	done     chan struct{}
	wg       sync.WaitGroup
	once     sync.Once
}

func newWatcher(n int) *watcher {
	return &watcher{failures: make(chan failure, n), done: make(chan struct{})}
}

// watch начинает следить за компонентом, если он реализует Failer.
func (w *watcher) watch(c *component) {
	f, ok := c.c.(Failer)
	if !ok {
		return
	}
	ch := f.Failed()
	forward := func(err error, ok bool) {
		if ok && err != nil { // закрытый канал или nil — не отказ
			w.failures <- failure{name: c.name, err: err}
		}
	}
	w.wg.Go(func() {
		select {
		case err, ok := <-ch:
			forward(err, ok)
		case <-w.done:
			// Отказ, отправленный до конца Run, не должен потеряться.
			select {
			case err, ok := <-ch:
				forward(err, ok)
			default:
			}
		}
	})
}

// pending забирает отказы, уже готовые к доставке, не блокируясь.
func (w *watcher) pending() []failure {
	var res []failure
	for {
		select {
		case f := <-w.failures:
			res = append(res, f)
		default:
			return res
		}
	}
}

// close останавливает наблюдение и ждёт завершения горутин.
// После close все отказы доступны через pending.
func (w *watcher) close() {
	w.once.Do(func() {
		close(w.done)
		w.wg.Wait()
	})
}
