package guestwire

import (
	"context"
	"net"
	"testing"
	"time"
)

// Session.Stats asks over the shared session and decodes the reply; a
// pressure notice the guest sends first is an event, not the reply.
func TestSessionStats(t *testing.T) {
	host, guest := net.Pipe()
	defer guest.Close()
	_ = guest.SetDeadline(time.Now().Add(5 * time.Second))
	events := make(chan RunEvent, 4)
	session := NewSession(host, func(event RunEvent) { events <- event })
	defer session.Close()
	want := Stats{UptimeNS: 1, MemoryTotalKiB: 8 << 20, MemoryAvailableKiB: 6 << 20, AgentRSSKiB: 9, MemoryUsedKiB: 700 << 10, MemoryStall: 12, OOMKills: 3, MemoryBalloonKiB: 1 << 20, MemoryCommittedKiB: 2 << 20}
	go func() {
		frame, err := ReadFrame(guest, nil)
		if err != nil || frame.Kind != StatsRequest {
			return
		}
		_ = WriteFrame(guest, Frame{Kind: MemoryPressure})
		_ = WriteFrame(guest, want.Frame())
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	got, err := session.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("stats %+v, want %+v", got, want)
	}
	select {
	case event := <-events:
		if event.Kind != MemoryPressure {
			t.Fatalf("event kind %d, want MemoryPressure", event.Kind)
		}
	case <-time.After(time.Second):
		t.Fatal("the pressure notice was not delivered as an event")
	}
}

func TestDecodeStatsSizes(t *testing.T) {
	full := Stats{UptimeNS: 5, MemoryTotalKiB: 6, MemoryUsedKiB: 7, OOMKills: 8, MemoryBalloonKiB: 0, MemoryCommittedKiB: 9}
	if got, err := DecodeStats(full.Frame()); err != nil || got != full {
		t.Fatalf("nine-word sample: %+v, %v", got, err)
	}
	for _, tc := range []struct {
		words int
		want  Stats
	}{
		{4, Stats{UptimeNS: 5, MemoryTotalKiB: 6, MemoryBalloonKiB: StatsAbsent, MemoryCommittedKiB: StatsAbsent}},
		{7, Stats{UptimeNS: 5, MemoryTotalKiB: 6, MemoryUsedKiB: 7, OOMKills: 8, MemoryBalloonKiB: StatsAbsent, MemoryCommittedKiB: StatsAbsent}},
		{8, Stats{UptimeNS: 5, MemoryTotalKiB: 6, MemoryUsedKiB: 7, OOMKills: 8, MemoryBalloonKiB: 0, MemoryCommittedKiB: StatsAbsent}},
	} {
		short := full.Frame()
		short.Payload = short.Payload[:tc.words*8]
		if got, err := DecodeStats(short); err != nil || got != tc.want {
			t.Fatalf("%d-word sample: %+v, %v", tc.words, got, err)
		}
	}
	for _, size := range []int{12, 24, 80} {
		if _, err := DecodeStats(Frame{Kind: StatsMessage, Payload: make([]byte, size)}); err == nil {
			t.Fatalf("a %d-byte sample decoded", size)
		}
	}
}
