package lifecycle

import "sync"

// failure — отказ компонента из Failer.Failed().
type failure struct {
	name string
	err  error
}

// watcher следит за каналами Failed() и Finished() запущенных компонентов и
// пересылает отказы и «сделано» в общие каналы. Его горутины завершаются
// вместе с Run (close), а не по закрытию каналов компонентов.
//
// Общие каналы буферизованы на число компонентов: каждый наблюдатель
// отправляет не более одного отказа и одного «сделано» и никогда не
// блокируется, поэтому после close все события гарантированно лежат в буфере.
//
// Если компонент реализует и Failer, и Finisher, отказ важнее: при закрытии
// Finished наблюдатель сначала проверяет Failed, и при отказе «сделано» не
// пересылается.
type watcher struct {
	failures chan failure
	finished chan string
	done     chan struct{}
	wg       sync.WaitGroup
	once     sync.Once
}

func newWatcher(n int) *watcher {
	return &watcher{
		failures: make(chan failure, n),
		finished: make(chan string, n),
		done:     make(chan struct{}),
	}
}

// watch начинает следить за компонентом, если он реализует Failer или Finisher.
func (w *watcher) watch(c *component) {
	var fch <-chan error
	var dch <-chan struct{}
	if f, ok := c.c.(Failer); ok {
		fch = f.Failed()
	}
	if d, ok := c.c.(Finisher); ok {
		dch = d.Finished()
	}
	if fch == nil && dch == nil {
		return
	}
	// tryFail забирает готовый отказ без блокировки; true — отказ переслан.
	tryFail := func() bool {
		if fch == nil {
			return false
		}
		select {
		case err, ok := <-fch:
			if ok && err != nil {
				w.failures <- failure{name: c.name, err: err}
				return true
			}
			fch = nil // закрытый канал или nil — не отказ, дальше не следим
		default:
		}
		return false
	}
	w.wg.Go(func() {
		for fch != nil || dch != nil {
			select {
			case err, ok := <-fch:
				if ok && err != nil {
					w.failures <- failure{name: c.name, err: err}
					return
				}
				fch = nil
			case <-dch:
				if tryFail() {
					return
				}
				w.finished <- c.name
				dch = nil
			case <-w.done:
				// События, отправленные до конца Run, не должны потеряться.
				if tryFail() {
					return
				}
				if dch != nil {
					select {
					case <-dch:
						w.finished <- c.name
					default:
					}
				}
				return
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
// После close все отказы доступны через pending, «сделано» — в finished.
func (w *watcher) close() {
	w.once.Do(func() {
		close(w.done)
		w.wg.Wait()
	})
}
