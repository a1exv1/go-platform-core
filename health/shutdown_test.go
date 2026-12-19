package health_test

import (
	"sync"
	"testing"

	"github.com/a1exv1/go-platform-core/health"
)

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestShuttingDownClosedByMark(t *testing.T) {
	t.Parallel()
	h := health.New()
	ch := h.ShuttingDown()
	if ch == nil {
		t.Fatal("ShuttingDown() = nil до MarkShuttingDown")
	}
	if isClosed(ch) {
		t.Fatal("канал закрыт до MarkShuttingDown")
	}
	h.MarkStarted()
	if isClosed(ch) {
		t.Fatal("канал закрыт после MarkStarted")
	}

	h.MarkShuttingDown()
	if !isClosed(ch) {
		t.Fatal("канал открыт после MarkShuttingDown")
	}
	h.MarkShuttingDown() // повторный вызов не паникует
	if h.ShuttingDown() != ch {
		t.Error("ShuttingDown() вернул другой канал: канал должен быть один на экземпляр")
	}
}

func TestShuttingDownConcurrentMark(t *testing.T) {
	t.Parallel()
	h := health.New()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(h.MarkShuttingDown)
		wg.Go(func() { <-h.ShuttingDown() })
	}
	wg.Wait()
	if !isClosed(h.ShuttingDown()) {
		t.Fatal("канал открыт после MarkShuttingDown")
	}
}

// Читатель, увидевший закрытый канал, уже получает от Ready «не готов»:
// адаптер grpc.health.v1 по сигналу отдаёт NOT_SERVING и может сверить его с Ready.
func TestShuttingDownClosedImpliesNotReady(t *testing.T) {
	t.Parallel()
	for range 1000 {
		h := health.New()
		h.MarkStarted()
		done := make(chan bool)
		go func() {
			<-h.ShuttingDown()
			r := h.Ready(t.Context())
			_, shutdown := r.Checks["shutdown"]
			done <- !r.OK && shutdown
		}()
		h.MarkShuttingDown()
		if !<-done {
			t.Fatal("канал закрыт, а Ready ещё не отвечает «остановка»")
		}
	}
}

// Нулевое значение Health не паникует на сигнале остановки.
func TestShuttingDownZeroValue(t *testing.T) {
	t.Parallel()
	var h health.Health
	ch := h.ShuttingDown()
	if isClosed(ch) {
		t.Fatal("канал закрыт до MarkShuttingDown")
	}
	h.MarkShuttingDown()
	if !isClosed(ch) {
		t.Fatal("канал открыт после MarkShuttingDown")
	}
}
