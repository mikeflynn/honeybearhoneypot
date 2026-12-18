package entity

import (
	"testing"
	"time"
)

// A full subscriber buffer must not block Publish (and thus SSH sessions).
func TestPublishDoesNotBlockOnFullSubscriber(t *testing.T) {
	ch := EventSubscribe("test-full")
	defer EventUnsubscribe("test-full")

	done := make(chan struct{})
	go func() {
		for range cap(ch) + 5 {
			(&Event{Type: "typed"}).Publish()
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish blocked on a full subscriber channel")
	}
	if len(ch) != cap(ch) {
		t.Fatalf("subscriber got %d events, want buffer filled (%d)", len(ch), cap(ch))
	}
}
