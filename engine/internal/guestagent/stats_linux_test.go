package guestagent

import (
	"testing"

	"github.com/OpenFabrica/Fabo/engine/internal/guestwire"
)

func TestBalloonKiB(t *testing.T) {
	const withBalloon = "MemTotal:       12318832 kB\nMemAvailable:     308432 kB\nCommitted_AS:     592356 kB\nBalloon:        11195392 kB\n"
	const withoutBalloon = "MemTotal:       12318832 kB\nMemAvailable:     308432 kB\n"
	const vmstat = "nr_free_pages 100\nnr_balloon_pages 2864640\noom_kill 0\n"
	for _, tc := range []struct {
		name            string
		meminfo, vmstat string
		isVMInit        bool
		want            uint64
	}{
		{"meminfo line", withBalloon, vmstat, true, 11195392},
		{"vmstat pages in the VM", withoutBalloon, vmstat, true, 2864640 * 4},
		{"no vmstat fallback outside the VM", withoutBalloon, vmstat, false, guestwire.StatsAbsent},
		{"no balloon at all", withoutBalloon, "nr_free_pages 100\n", true, guestwire.StatsAbsent},
		{"empty balloon", "Balloon:              0 kB\n", vmstat, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := balloonKiB(tc.meminfo, tc.vmstat, tc.isVMInit, 4096); got != tc.want {
				t.Fatalf("balloonKiB = %d, want %d", got, tc.want)
			}
		})
	}
	if got := optionalField(withBalloon, "Committed_AS:"); got != 592356 {
		t.Fatalf("Committed_AS = %d", got)
	}
	if got := optionalField(withoutBalloon, "Committed_AS:"); got != guestwire.StatsAbsent {
		t.Fatalf("missing Committed_AS = %d", got)
	}
}

func TestGlobalReclaimEvents(t *testing.T) {
	const vmstat = "pgscan_kswapd 100\npgscan_direct 5000\nallocstall_dma 1\nallocstall_normal 20\nallocstall_movable 3\nworkingset_refault_file 999\n"
	if got := globalReclaimEvents(vmstat); got != 124 {
		t.Fatalf("globalReclaimEvents = %d, want 124", got)
	}
	if got := globalReclaimEvents("nr_free_pages 1\n"); got != 0 {
		t.Fatalf("no reclaim counters = %d", got)
	}
}
