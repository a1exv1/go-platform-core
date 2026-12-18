package lifecycle

import (
	"testing"
	"time"
)

func timing(o options) [3]time.Duration {
	return [3]time.Duration{o.startTimeout, o.drainDelay, o.shutdownTimeout}
}

func TestServicePresetEqualsDefaults(t *testing.T) {
	t.Parallel()
	if got, want := timing(New(ServicePreset()).opts), timing(New().opts); got != want {
		t.Errorf("ServicePreset = %v, defaults = %v", got, want)
	}
}

func TestWorkerPresetNoDrain(t *testing.T) {
	t.Parallel()
	want := [3]time.Duration{defaultStartTimeout, 0, defaultShutdownTimeout}
	if got := timing(New(WorkerPreset()).opts); got != want {
		t.Errorf("WorkerPreset = %v, want %v", got, want)
	}
}

func TestPresetOverrideOrder(t *testing.T) {
	t.Parallel()
	if d := New(WorkerPreset(), WithDrainDelay(time.Second)).opts.drainDelay; d != time.Second {
		t.Errorf("option after preset: drain = %v, want 1s", d)
	}
	if d := New(WithDrainDelay(time.Second), WorkerPreset()).opts.drainDelay; d != 0 {
		t.Errorf("preset after option: drain = %v, want 0", d)
	}
	if d := New(WithShutdownTimeout(time.Minute), ServicePreset()).opts.shutdownTimeout; d != defaultShutdownTimeout {
		t.Errorf("ServicePreset after option: shutdown = %v", d)
	}
}
