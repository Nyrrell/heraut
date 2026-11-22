package hub

import "testing"

func TestNotifyWakesEverySubscriberOnce(t *testing.T) {
	h := New()
	a, unsubA := h.Subscribe()
	b, unsubB := h.Subscribe()
	defer unsubB()

	h.Notify()
	h.Notify() // coalesced with the first one: never blocks
	for name, c := range map[string]<-chan struct{}{"a": a, "b": b} {
		select {
		case <-c:
		default:
			t.Errorf("%s not woken", name)
		}
		select {
		case <-c:
			t.Errorf("%s woken twice", name)
		default:
		}
	}

	unsubA()
	if h.Subscribers() != 1 {
		t.Errorf("subscribers = %d, want 1", h.Subscribers())
	}
	h.Notify()
	select {
	case <-a:
		t.Error("unsubscribed channel woken")
	default:
	}
}

func TestClose(t *testing.T) {
	h := New()
	h.Close()
	h.Close() // safe twice
	select {
	case <-h.Done():
	default:
		t.Error("Done not closed")
	}
}
