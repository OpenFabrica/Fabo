package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/OpenFabrica/Fabo/engine/internal/guestwire"
)

const mib = 1 << 20

func guestStats(usedMiB, totalMiB, availableMiB, balloonMiB uint64) guestwire.Stats {
	return guestwire.Stats{
		MemoryUsedKiB: usedMiB << 10, MemoryTotalKiB: totalMiB << 10, MemoryAvailableKiB: availableMiB << 10,
		MemoryBalloonKiB: balloonMiB << 10, MemoryCommittedKiB: guestwire.StatsAbsent,
	}
}

func TestBalloonHeadroomAndFloor(t *testing.T) {
	for _, tc := range []struct{ ceiling, headroom uint64 }{
		{1024 * mib, 512 * mib}, {4096 * mib, 1024 * mib}, {12288 * mib, 2048 * mib},
	} {
		if got := balloonHeadroom(tc.ceiling); got != tc.headroom {
			t.Fatalf("headroom of %d MiB = %d MiB, want %d MiB", tc.ceiling/mib, got/mib, tc.headroom/mib)
		}
	}
	if got := balloonFloor(12288*mib, true); got != 3072*mib {
		t.Fatalf("active floor = %d MiB", got/mib)
	}
	if got := balloonFloor(2048*mib, true); got != 1024*mib {
		t.Fatalf("active floor of a small VM = %d MiB", got/mib)
	}
	if got := balloonFloor(12288*mib, false); got != 256*mib {
		t.Fatalf("idle floor = %d MiB", got/mib)
	}
}

func TestNextBalloonTarget(t *testing.T) {
	const ceiling, reserve = 12288 * mib, 258 * mib
	const total = (ceiling - reserve) / mib
	for _, tc := range []struct {
		name         string
		stats        guestwire.Stats
		floor, peak  uint64
		target, want uint64
	}{
		{"boot shrinks a step", guestStats(330, total, total-400, 0), 256 * mib, 0, ceiling, ceiling - 128*mib},
		{"settles at need plus headroom", guestStats(330, total, 2048, ceiling/mib-2700), 256 * mib, 0, 2700 * mib, 2700 * mib},
		{"no shrink while MemAvailable is under headroom", guestStats(330, total, 1500, ceiling/mib-2000), 256 * mib, 0, 4000 * mib, 4000 * mib},
		{"grows at once to need plus headroom", guestStats(330, total, 100, ceiling/mib-842), 256 * mib, 0, 842 * mib, (842 - 100 + 2048) * mib},
		{"kernel reserve counts without a balloon reading", guestwire.Stats{MemoryUsedKiB: 330 << 10, MemoryTotalKiB: total << 10, MemoryAvailableKiB: 4000 << 10, MemoryBalloonKiB: guestwire.StatsAbsent, MemoryCommittedKiB: guestwire.StatsAbsent}, 256 * mib, 0, 2636 * mib, 2636 * mib},
		{"committed address space counts", guestwire.Stats{MemoryUsedKiB: 330 << 10, MemoryTotalKiB: total << 10, MemoryAvailableKiB: 4100 << 10, MemoryBalloonKiB: (ceiling/mib - 5400) << 10, MemoryCommittedKiB: 3000 << 10}, 256 * mib, 0, 5400 * mib, 5306 * mib},
		{"committed need is capped", guestwire.Stats{MemoryUsedKiB: 330 << 10, MemoryTotalKiB: total << 10, MemoryAvailableKiB: 6000 << 10, MemoryBalloonKiB: (ceiling/mib - 8000) << 10, MemoryCommittedKiB: 100000 << 10}, 256 * mib, 0, 8000 * mib, 7872 * mib},
		{"held peak keeps the target", guestStats(330, total, 4000, ceiling/mib-4600), 256 * mib, 2552 * mib, 4600 * mib, 4600 * mib},
		{"floor with running containers", guestStats(100, total, 3000, ceiling/mib-3200), 3072 * mib, 0, 3200 * mib, 3072 * mib},
		{"never above the ceiling", guestStats(11000, total, 50, 0), 256 * mib, 0, ceiling, ceiling},
		{"small moves wait", guestStats(330, total, 2100, ceiling/mib-2700), 256 * mib, 0, 2700 * mib, 2700 * mib},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := nextBalloonTarget(guestMemoryFrom(tc.stats), ceiling, tc.floor, tc.peak, tc.target)
			if got != tc.want {
				t.Fatalf("nextBalloonTarget = %d MiB, want %d MiB", got/mib, tc.want/mib)
			}
		})
	}
	if got := grownBalloonTarget(1000*mib, ceiling); got != 2024*mib {
		t.Fatalf("grow from 1000 MiB = %d MiB", got/mib)
	}
	if got := grownBalloonTarget(ceiling-100*mib, ceiling); got != ceiling {
		t.Fatalf("grow near the ceiling = %d MiB", got/mib)
	}
}

type simulatedGuest struct {
	ceiling, kernelReserve, anon, kernel, fileWorkingSet uint64
}

func (g simulatedGuest) usable(target uint64) uint64 {
	return saturatingSub(target, g.kernelReserve)
}

func (g simulatedGuest) stalls(target uint64) bool {
	return g.usable(target) < g.anon+g.kernel+g.fileWorkingSet+64*mib
}

func (g simulatedGuest) stats(target uint64) guestwire.Stats {
	return guestwire.Stats{
		MemoryUsedKiB:      (g.anon + g.kernel) >> 10,
		MemoryTotalKiB:     (g.ceiling - g.kernelReserve) >> 10,
		MemoryAvailableKiB: saturatingSub(g.usable(target), g.anon+g.kernel) >> 10,
		MemoryBalloonKiB:   (g.ceiling - target) >> 10,
		MemoryCommittedKiB: guestwire.StatsAbsent,
	}
}

type balloonRun struct {
	targets []uint64
	stalls  []int
}

func (r balloonRun) movesFrom(second int) int {
	moves := 0
	for i := max(second, 1); i < len(r.targets); i++ {
		if r.targets[i] != r.targets[i-1] {
			moves++
		}
	}
	return moves
}

func (r balloonRun) stallsFrom(second int) int {
	count := 0
	for _, at := range r.stalls {
		if at >= second {
			count++
		}
	}
	return count
}

func (r balloonRun) movedBytesFrom(second int) uint64 {
	var moved uint64
	for i := max(second, 1); i < len(r.targets); i++ {
		moved += absDiff(r.targets[i], r.targets[i-1])
	}
	return moved
}

func simulateBalloon(guest func(second int) simulatedGuest, seconds int, hasRunningContainers bool, unfixableStall func(second int) bool) balloonRun {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	first := guest(0)
	policy := balloonPolicy{ceiling: first.ceiling}
	target := first.ceiling
	var run balloonRun
	for second := range seconds {
		g := guest(second)
		hadStall := g.stalls(target) || unfixableStall(second)
		if hadStall {
			run.stalls = append(run.stalls, second)
			target = grownBalloonTarget(target, g.ceiling)
		}
		target = policy.next(g.stats(target), hasRunningContainers, target, hadStall, start.Add(time.Duration(second)*time.Second))
		run.targets = append(run.targets, target)
	}
	return run
}

func never(int) bool { return false }

func TestBalloonSettlesOnTheMeasuredIdleGuest(t *testing.T) {
	guest := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 330 * mib, kernel: 60 * mib, fileWorkingSet: 300 * mib}
	run := simulateBalloon(func(int) simulatedGuest { return guest }, 2*3600, false, never)
	if len(run.stalls) != 0 {
		t.Fatalf("the guest stalled at seconds %v", run.stalls)
	}
	if moves := run.movesFrom(10 * 60); moves != 0 {
		t.Fatalf("%d target moves after ten minutes, want 0", moves)
	}
	if final := run.targets[len(run.targets)-1]; final > 4*1024*mib || guest.stalls(final) {
		t.Fatalf("settled at %d MiB", final/mib)
	}
}

func TestBalloonDoesNotShrinkRightAfterAStall(t *testing.T) {
	guest := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 2048 * mib, kernel: 200 * mib, fileWorkingSet: 2500 * mib}
	run := simulateBalloon(func(int) simulatedGuest { return guest }, 3600, true, never)
	if len(run.stalls) == 0 {
		t.Fatal("the working set fits in the headroom; the test needs one that does not")
	}
	for _, at := range run.stalls {
		for second := at + 1; second < min(at+60, len(run.targets)); second++ {
			if run.targets[second] < run.targets[second-1] {
				t.Fatalf("shrank %ds after the stall at %ds", second-at, at)
			}
		}
	}
}

func TestBalloonCyclesSlowlyWhenTheFileWorkingSetOutgrowsHeadroom(t *testing.T) {
	guest := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 2048 * mib, kernel: 200 * mib, fileWorkingSet: 3 * 1024 * mib}
	run := simulateBalloon(func(int) simulatedGuest { return guest }, 4*3600, true, never)
	if len(run.stalls) < 3 {
		t.Fatalf("stalls %v: the working set should outgrow the headroom", run.stalls)
	}
	for i := 1; i < len(run.stalls); i++ {
		if gap := run.stalls[i] - run.stalls[i-1]; gap < 120 {
			t.Fatalf("stalls %d s apart: %v", gap, run.stalls)
		}
	}
	if moved := run.movedBytesFrom(3600); moved > 3*30*2*balloonGrow {
		t.Fatalf("moved %d MiB in the last three hours", moved/mib)
	}
}

func TestBalloonReturnsMemoryBetweenStallsMoreMemoryDoesNotFix(t *testing.T) {
	guest := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 330 * mib, kernel: 60 * mib, fileWorkingSet: 300 * mib}
	periods := []int{600, 1800}
	for period := 180; period <= 300; period += 10 {
		periods = append(periods, period)
	}
	for _, period := range periods {
		run := simulateBalloon(func(int) simulatedGuest { return guest }, 4*3600, true, func(second int) bool { return second > 0 && second%period == 0 })
		var sum uint64
		late := run.targets[2*3600:]
		for _, target := range late {
			sum += target
		}
		if mean := sum / uint64(len(late)); mean > 5*1024*mib {
			t.Fatalf("a stall every %d s: mean target %d MiB over the last two hours", period, mean/mib)
		}
	}
}

func TestBalloonGivesMemoryBackAfterTheWorkloadEnds(t *testing.T) {
	busy := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 6 * 1024 * mib, kernel: 300 * mib, fileWorkingSet: 1024 * mib}
	idle := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 330 * mib, kernel: 60 * mib, fileWorkingSet: 300 * mib}
	run := simulateBalloon(func(second int) simulatedGuest {
		if second < 1800 {
			return busy
		}
		return idle
	}, 3600, false, never)
	if busyTarget := run.targets[1799]; busyTarget < 8*1024*mib {
		t.Fatalf("busy target %d MiB", busyTarget/mib)
	}
	if final := run.targets[len(run.targets)-1]; final > 3*1024*mib {
		t.Fatalf("still %d MiB half an hour after the workload ended", final/mib)
	}
}

func TestBalloonKeepsTheActiveFloorWhileContainersComeAndGo(t *testing.T) {
	guest := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 330 * mib, kernel: 60 * mib, fileWorkingSet: 300 * mib}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	policy := balloonPolicy{ceiling: guest.ceiling}
	target := guest.ceiling
	moves := 0
	for second := range 3600 {
		isRunning := second%30 < 5
		next := policy.next(guest.stats(target), isRunning, target, false, start.Add(time.Duration(second)*time.Second))
		if second >= 600 && next != target {
			moves++
		}
		target = next
	}
	if moves != 0 || target != balloonFloor(guest.ceiling, true) {
		t.Fatalf("%d moves after ten minutes, target %d MiB", moves, target/mib)
	}
	for second := 3600; second < 3600+600; second++ {
		target = policy.next(guest.stats(target), false, target, false, start.Add(time.Duration(second)*time.Second))
	}
	if target >= balloonFloor(guest.ceiling, true) {
		t.Fatalf("the active floor outlived the containers: %d MiB", target/mib)
	}
}

func TestBalloonGivesMemoryBackAfterAStallingWorkloadEnds(t *testing.T) {
	stalling := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 2048 * mib, kernel: 200 * mib, fileWorkingSet: 3 * 1024 * mib}
	idle := simulatedGuest{ceiling: 12288 * mib, kernelReserve: 258 * mib, anon: 330 * mib, kernel: 60 * mib, fileWorkingSet: 300 * mib}
	const workloadEnds = 2 * 3600
	run := simulateBalloon(func(second int) simulatedGuest {
		if second < workloadEnds {
			return stalling
		}
		return idle
	}, workloadEnds+3600, false, never)
	if run.stallsFrom(0) < 3 {
		t.Fatalf("stalls %v: the workload should stall", run.stalls)
	}
	deadline := workloadEnds + int((15 * time.Minute).Seconds())
	if target := run.targets[deadline]; target > 3*1024*mib {
		t.Fatalf("still %d MiB %v after the workload ended", target/mib, time.Duration(deadline-workloadEnds)*time.Second)
	}
}

func TestBalloonRun(t *testing.T) {
	var mu sync.Mutex
	var sets []uint64
	refuse := true
	attempts := make(chan uint64, 16)
	set := func(bytes uint64) bool {
		mu.Lock()
		defer mu.Unlock()
		attempts <- bytes
		if refuse {
			return false
		}
		sets = append(sets, bytes)
		return true
	}
	b := newBalloon(set, 2048*mib)
	samples := make(chan guestwire.Stats)
	b.stats = func(ctx context.Context) (guestwire.Stats, error) {
		select {
		case s, ok := <-samples:
			if !ok {
				return guestwire.Stats{}, errors.New("no guest")
			}
			return s, nil
		case <-ctx.Done():
			return guestwire.Stats{}, ctx.Err()
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { b.run(ctx, 5*time.Millisecond, time.Now); close(done) }()
	waitAttempt := func(want uint64) {
		t.Helper()
		select {
		case got := <-attempts:
			if got != want {
				t.Fatalf("set(%d MiB), want set(%d MiB)", got/mib, want/mib)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no set(%d MiB)", want/mib)
		}
	}
	idleGuest := guestStats(500, 2048, 900, 0)
	samples <- idleGuest
	waitAttempt(1920 * mib)
	if b.target.Load() != 2048*mib {
		t.Fatalf("a refused target was kept: %d MiB", b.target.Load()/mib)
	}
	if b.used.Load() != 500*mib {
		t.Fatalf("used %d", b.used.Load())
	}
	mu.Lock()
	refuse = false
	mu.Unlock()
	samples <- idleGuest
	waitAttempt(1920 * mib)
	b.notifyPressure()
	b.notifyPressure()
	waitAttempt(2048 * mib)
	samples <- idleGuest
	samples <- idleGuest
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("run did not end with its context")
	}
	select {
	case got := <-attempts:
		t.Fatalf("set(%d MiB) during the hold after a stall", got/mib)
	default:
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sets) != 2 || sets[0] != 1920*mib || sets[1] != 2048*mib || b.target.Load() != 2048*mib {
		t.Fatalf("targets set: %v, target %d MiB", sets, b.target.Load()/mib)
	}
}
