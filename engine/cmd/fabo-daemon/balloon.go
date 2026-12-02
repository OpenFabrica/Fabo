package main

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/OpenFabrica/Fabo/engine/internal/guestwire"
)

// Dynamic memory, as upstream Kiri does it since #891: the VM boots with
// all of its memory, and the balloon keeps the guest's MemAvailable at a
// headroom proportional to the VM's memory, giving the rest back to macOS.
// What the guest needs is read from its own MemAvailable and balloon size,
// so the kernel's reserve, uncharged kernel memory and the page cache the
// guest cannot drop all count. A memory stall grows the VM at once and
// holds that size for a minute before it decays.
const (
	balloonHeadroomMin     = 512 << 20
	balloonHeadroomMax     = 2 << 30
	balloonFloorIdle       = 256 << 20
	balloonFloorActiveMin  = 1 << 30
	balloonCommitOverhead  = 4 << 30
	balloonGrow            = 1 << 30
	balloonShrinkStep      = 128 << 20
	balloonDeadband        = 64 << 20
	balloonShrinkCooldown  = 60 * time.Second
	balloonPeakDecayPeriod = 5 * time.Second
	balloonPeakDecayStep   = 64 << 20
	balloonInterval        = time.Second
)

func balloonHeadroom(ceiling uint64) uint64 {
	return min(max(ceiling/4, balloonHeadroomMin), balloonHeadroomMax)
}

func balloonFloor(ceiling uint64, hasRunningContainers bool) uint64 {
	if hasRunningContainers {
		return min(max(ceiling/4, balloonFloorActiveMin), ceiling)
	}
	return min(balloonFloorIdle, ceiling)
}

type guestMemory struct {
	used, total, available uint64
	balloon, committed     uint64
	hasBalloon             bool
	hasCommitted           bool
}

func guestMemoryFrom(stats guestwire.Stats) guestMemory {
	return guestMemory{
		used:         stats.MemoryUsedKiB << 10,
		total:        stats.MemoryTotalKiB << 10,
		available:    stats.MemoryAvailableKiB << 10,
		balloon:      stats.MemoryBalloonKiB << 10,
		committed:    stats.MemoryCommittedKiB << 10,
		hasBalloon:   stats.MemoryBalloonKiB != guestwire.StatsAbsent,
		hasCommitted: stats.MemoryCommittedKiB != guestwire.StatsAbsent,
	}
}

func (m guestMemory) kernelReserve(ceiling uint64) uint64 {
	if m.total == 0 {
		return 0
	}
	return saturatingSub(ceiling, m.total)
}

func (m guestMemory) liveNeed(ceiling uint64) uint64 {
	needFromUsed := m.used + m.kernelReserve(ceiling)
	if !m.hasBalloon || m.total == 0 {
		return min(needFromUsed, ceiling)
	}
	return min(max(saturatingSub(ceiling, m.balloon+m.available), needFromUsed), ceiling)
}

func (m guestMemory) committedNeed(ceiling uint64) uint64 {
	if !m.hasCommitted {
		return 0
	}
	overheadCap := m.used + min(ceiling/2, balloonCommitOverhead)
	return min(m.committed, overheadCap) + m.kernelReserve(ceiling)
}

func nextBalloonTarget(memory guestMemory, ceiling, floor, peak, target uint64) uint64 {
	headroom := balloonHeadroom(ceiling)
	need := max(memory.liveNeed(ceiling), memory.committedNeed(ceiling), peak)
	want := min(max(need+headroom, floor), ceiling)
	if memory.total != 0 {
		switch {
		case !memory.hasBalloon:
			want = max(want, saturatingSub(min(target, ceiling), saturatingSub(memory.available, headroom)))
		case memory.available < headroom:
			want = max(want, min(target, ceiling))
		}
	}
	next := want
	if want < target {
		next = max(want, saturatingSub(target, balloonShrinkStep))
	}
	next &^= 1<<20 - 1
	if absDiff(next, target) < balloonDeadband {
		return target
	}
	return next
}

type balloonPolicy struct {
	ceiling    uint64
	peak       uint64
	holdUntil  time.Time
	lastDecay  time.Time
	lastActive time.Time
}

func (p *balloonPolicy) hold(now time.Time) {
	p.holdUntil = now.Add(balloonShrinkCooldown)
	p.lastDecay = time.Time{}
}

func (p *balloonPolicy) decayPeak(liveNeed uint64, now time.Time) {
	if p.peak <= liveNeed || p.holdUntil.IsZero() || now.Before(p.holdUntil) {
		return
	}
	decayFrom := p.holdUntil
	if p.lastDecay.After(decayFrom) {
		decayFrom = p.lastDecay
	}
	steps := uint64(now.Sub(decayFrom) / balloonPeakDecayPeriod)
	if steps == 0 {
		return
	}
	drop := steps * balloonPeakDecayStep
	if saturatingSub(p.peak, drop) <= liveNeed {
		p.peak = liveNeed
		p.lastDecay = now
		return
	}
	p.peak -= drop
	p.lastDecay = decayFrom.Add(time.Duration(steps) * balloonPeakDecayPeriod)
}

func (p *balloonPolicy) next(stats guestwire.Stats, hasRunningContainers bool, target uint64, hadStall bool, now time.Time) uint64 {
	memory := guestMemoryFrom(stats)
	headroom := balloonHeadroom(p.ceiling)
	liveNeed := memory.liveNeed(p.ceiling)
	if hadStall {
		p.peak = max(p.peak, saturatingSub(min(target, p.ceiling), headroom))
		p.hold(now)
	}
	if liveNeed > p.peak {
		p.peak = liveNeed
		p.hold(now)
	}
	p.decayPeak(liveNeed, now)
	if hasRunningContainers {
		p.lastActive = now
	}
	wasRecentlyActive := !p.lastActive.IsZero() && now.Sub(p.lastActive) < balloonShrinkCooldown
	next := nextBalloonTarget(memory, p.ceiling, balloonFloor(p.ceiling, wasRecentlyActive), p.peak, target)
	if next > target {
		demand := min(max(liveNeed, memory.committedNeed(p.ceiling)), p.ceiling)
		if demand+headroom > target {
			p.peak = max(p.peak, demand)
		}
		p.hold(now)
	}
	return next
}

func grownBalloonTarget(target, ceiling uint64) uint64 {
	return min(target+balloonGrow, ceiling)
}

func saturatingSub(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}

func absDiff(a, b uint64) uint64 {
	if a < b {
		return b - a
	}
	return a - b
}

// balloon drives one VM's memory balloon for as long as that VM runs.
type balloon struct {
	// set asks the VM to run in the given bytes; false once it is gone.
	set func(bytes uint64) bool
	// stats samples the guest; set once the engine for this VM exists.
	stats                func(context.Context) (guestwire.Stats, error)
	hasRunningContainers func() bool
	ceiling              uint64
	pressure             chan struct{}
	target               atomic.Uint64
	used                 atomic.Uint64
}

// newBalloon starts at the VM's full memory, where the balloon device is
// at boot.
func newBalloon(set func(uint64) bool, ceiling uint64) *balloon {
	b := &balloon{set: set, ceiling: ceiling, pressure: make(chan struct{}, 1)}
	b.target.Store(ceiling)
	return b
}

// notifyPressure is called on the guest session's reader for each stall
// notice. It never blocks: one pending notice is enough.
func (b *balloon) notifyPressure() {
	select {
	case b.pressure <- struct{}{}:
	default:
	}
}

// run samples the guest every interval and moves the target, and grows it
// on each stall notice, until ctx ends with the VM.
func (b *balloon) run(ctx context.Context, interval time.Duration, now func() time.Time) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	policy := balloonPolicy{ceiling: b.ceiling}
	hadStall := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-b.pressure:
			hadStall = true
			b.apply(grownBalloonTarget(b.target.Load(), b.ceiling))
		case <-ticker.C:
			// A sample waits behind any guest request in flight; a slow
			// one is skipped rather than queued.
			sampleCtx, cancel := context.WithTimeout(ctx, interval)
			stats, err := b.stats(sampleCtx)
			cancel()
			if err != nil || stats.MemoryUsedKiB == 0 {
				continue
			}
			b.used.Store(stats.MemoryUsedKiB << 10)
			isActive := b.hasRunningContainers != nil && b.hasRunningContainers()
			b.apply(policy.next(stats, isActive, b.target.Load(), hadStall, now()))
			hadStall = false
		}
	}
}

// apply sets a new target, keeping the old one if the VM refused it.
func (b *balloon) apply(next uint64) {
	if next != b.target.Load() && b.set(next) {
		b.target.Store(next)
	}
}
