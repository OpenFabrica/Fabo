//go:build linux || darwin

package localengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OpenFabrica/Fabo/engine/internal/hostagent"
)

func TestDiskUsageFindsBlobAfterStatePathChanges(t *testing.T) {
	dir := t.TempDir()
	digest := strings.Repeat("a", 64)
	blobs := filepath.Join(dir, "blobs")
	if err := os.Mkdir(blobs, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blobs, digest), []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	image := Image{ID: "sha256:" + strings.Repeat("b", 64), Layers: []hostagent.Layer{
		{Digest: "sha256:" + digest, Path: filepath.Join(dir, "old", digest)},
	}}
	e := &Engine{state: &State{dir: dir}, images: map[string]Image{"test:latest": image}}
	report, err := e.measureDiskUsage(t.Context())
	if err != nil || report.LayersSize != 7 {
		t.Fatalf("layer size after path change: %d, %v", report.LayersSize, err)
	}
}

func TestCachedDiskUsageSingleflightAndInvalidation(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	e := &Engine{}
	e.diskCache.ttl = time.Minute
	e.diskCache.measure = func(context.Context) (diskUsage, error) {
		n := calls.Add(1)
		if n == 1 {
			close(started)
			<-release
		}
		return diskUsage{LayersSize: uint64(n * 100)}, nil
	}

	var wg sync.WaitGroup
	results := make([]uint64, 3)
	for i := range results {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, err := e.cachedDiskUsage(t.Context())
			if err != nil {
				t.Errorf("caller %d: %v", idx, err)
				return
			}
			results[idx] = res.LayersSize
		}(i)
	}
	<-started
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("expected 1 singleflight call, got %d", calls.Load())
	}
	for i, got := range results {
		if got != 100 {
			t.Fatalf("caller %d got %d, want 100", i, got)
		}
	}

	// Subsequent call within TTL hits cache without re-measuring.
	res, err := e.cachedDiskUsage(t.Context())
	if err != nil || res.LayersSize != 100 || calls.Load() != 1 {
		t.Fatalf("expected cached hit: res=%+v err=%v calls=%d", res, err, calls.Load())
	}

	// Mutation invalidates the cache so the next call re-measures.
	e.invalidateDiskUsage()
	res, err = e.cachedDiskUsage(t.Context())
	if err != nil || res.LayersSize != 200 || calls.Load() != 2 {
		t.Fatalf("expected fresh measurement after invalidation: res=%+v err=%v calls=%d", res, err, calls.Load())
	}
}
