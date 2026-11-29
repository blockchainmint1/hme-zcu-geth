package p2p

import (
	"bytes"
	"testing"
)

func TestZCUPingResponsesUseBoundedQueue(t *testing.T) {
	p := &Peer{pingRecv: make(chan struct{}, 16), closed: make(chan struct{})}
	for i := 0; i < cap(p.pingRecv); i++ {
		if err := p.handle(Msg{Code: pingMsg, Payload: bytes.NewReader(nil)}); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(p.pingRecv); got != 16 {
		t.Fatalf("queued pings = %d, want bounded queue capacity 16", got)
	}
	// A full queue waits for the tracked ping loop or peer shutdown; it never
	// launches one goroutine per inbound ping as the vulnerable code did.
	close(p.closed)
	if err := p.handle(Msg{Code: pingMsg, Payload: bytes.NewReader(nil)}); err != nil {
		t.Fatal(err)
	}
}
