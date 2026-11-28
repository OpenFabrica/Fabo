//go:build linux || darwin

package localengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OpenFabrica/Fabo/engine/internal/guestwire"
	"golang.org/x/sys/unix"
)

const (
	builderSettingsFile = "builder.json"
	builderGiB          = uint64(1 << 30)
)

type builderSettings struct {
	CacheGB  *uint64 `json:"cache_gb"`
	IdleSecs *uint64 `json:"idle_secs,omitempty"`
	// KeepDays drops cache no build has used for that many days, whatever
	// the cache's size; nil or 0 leaves age to the size limits.
	KeepDays *uint64 `json:"keep_days,omitempty"`
}

func (b *builderSettings) validate() error {
	if b.CacheGB != nil {
		if *b.CacheGB > 100_000 {
			return fmt.Errorf("%w: cache_gb must be a whole number of GB up to 100000", errInvalid)
		}
		if *b.CacheGB == 0 {
			b.CacheGB = nil
		}
	}
	if b.IdleSecs != nil && *b.IdleSecs > 7*86400 {
		return fmt.Errorf("%w: idle_secs must be 0 to 604800", errInvalid)
	}
	if b.KeepDays != nil {
		if *b.KeepDays > 3650 {
			return fmt.Errorf("%w: keep_days must be 0 to 3650", errInvalid)
		}
		if *b.KeepDays == 0 {
			b.KeepDays = nil
		}
	}
	return nil
}

func (s *State) loadBuilderSettings() (builderSettings, error) {
	var settings builderSettings
	data, err := os.ReadFile(filepath.Join(s.dir, builderSettingsFile))
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}
	if err == nil {
		err = settings.validate()
	}
	if err != nil {
		return builderSettings{}, fmt.Errorf("read builder settings: %v", err)
	}
	return settings, nil
}

func (s *State) updateBuilderSettings(cache json.RawMessage, idle, keep *uint64) (builderSettings, error) {
	s.builderSettingsMu.Lock()
	defer s.builderSettingsMu.Unlock()
	settings, err := s.loadBuilderSettings()
	if err != nil {
		return builderSettings{}, err
	}
	if len(cache) != 0 {
		var limit *uint64
		if err := json.Unmarshal(cache, &limit); err != nil {
			return builderSettings{}, fmt.Errorf("%w: cache_gb must be a whole number of GB", errInvalid)
		}
		settings.CacheGB = limit
	}
	if idle != nil {
		settings.IdleSecs = idle
	}
	if keep != nil {
		settings.KeepDays = keep
	}
	if err := settings.validate(); err != nil {
		return builderSettings{}, err
	}
	return settings, saveJSON(s.dir, builderSettingsFile, settings)
}

func builderIdleSeconds(settings builderSettings) uint64 {
	if idle, err := strconv.ParseUint(os.Getenv("FABO_BUILDER_IDLE_SECS"), 10, 64); err == nil && idle <= math.MaxInt64/uint64(time.Second) {
		return idle
	}
	if settings.IdleSecs != nil {
		return *settings.IdleSecs
	}
	return 300
}

func defaultBuilderCache(dir string) uint64 {
	const ceiling = 20 * builderGiB
	var stats unix.Statfs_t
	if err := unix.Statfs(dir, &stats); err != nil || stats.Bsize <= 0 {
		return ceiling
	}
	block := uint64(stats.Bsize)
	if stats.Blocks > math.MaxUint64/block {
		return ceiling
	}
	return min(ceiling, max(builderGiB, stats.Blocks*block/10))
}

func builderCacheLimit(settings builderSettings, fallback uint64) uint64 {
	if gb, err := strconv.ParseUint(os.Getenv("FABO_BUILD_CACHE_GB"), 10, 64); err == nil && gb <= math.MaxUint64/builderGiB {
		if gb == 0 {
			return fallback
		}
		return gb * builderGiB
	}
	if settings.CacheGB != nil {
		return *settings.CacheGB * builderGiB
	}
	return fallback
}

func (e *Engine) builderSettingsHTTP(w http.ResponseWriter, r *http.Request) {
	var settings builderSettings
	var err error
	if r.Method == http.MethodPost {
		var body struct {
			CacheGB  json.RawMessage `json:"cache_gb"`
			IdleSecs *uint64         `json:"idle_secs"`
			KeepDays *uint64         `json:"keep_days"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			writeError(w, fmt.Errorf("%w: invalid builder settings: %v", errInvalid, err))
			return
		}
		settings, err = e.state.updateBuilderSettings(body.CacheGB, body.IdleSecs, body.KeepDays)
	} else {
		settings, err = e.state.loadBuilderSettings()
	}
	if err != nil {
		writeError(w, err)
		return
	}
	name, state := e.defaultBuilder(), "none"
	e.mu.Lock()
	if c, err := e.find(name); err == nil {
		state = c.state
	}
	e.mu.Unlock()
	_, cacheOverride := os.LookupEnv("FABO_BUILD_CACHE_GB")
	_, idleOverride := os.LookupEnv("FABO_BUILDER_IDLE_SECS")
	defaultCache := defaultBuilderCache(e.state.dir)
	var keepDays uint64
	if settings.KeepDays != nil {
		keepDays = *settings.KeepDays
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"keep_days": keepDays, "min_free_percent": builderMinFreePercent, "platforms": e.builderPlatforms(),
		"cache_gb": settings.CacheGB, "default_cache_gb": defaultCache / builderGiB,
		"cache_limit": builderCacheLimit(settings, defaultCache), "idle_secs": builderIdleSeconds(settings),
		"image": managedBuilderImage, "container": name, "volume": name + "_state", "state": state,
		"overridden": cacheOverride || idleOverride,
	})
}

// builderMinFreePercent is the share of the disk holding the cache (the VM's
// data disk) that BuildKit keeps free: below it, cache above the reserved
// quarter of the limit goes even though the limit is not reached.
const builderMinFreePercent = 10

// builderPlatforms lists what the managed builder can run. BuildKit's own
// probe does not see Rosetta, so `docker buildx ls` showed linux/arm64 only
// while linux/amd64 builds ran.
func (e *Engine) builderPlatforms() []string {
	native := "linux/" + runtime.GOARCH
	if e.rosetta && runtime.GOARCH == "arm64" {
		return []string{native, "linux/amd64"}
	}
	return []string{native}
}

// builderWorkerConfig is the [worker.oci] part of buildkitd.toml. The rules
// are BuildKit's generated defaults with the free-space floor added, and
// before them the age rule when keep_days is set: explicit rules replace
// the generated ones, so all of them are written out.
func builderWorkerConfig(settings builderSettings, fallback uint64, platforms []string) string {
	limit := builderCacheLimit(settings, fallback)
	space := fmt.Sprintf("    reservedSpace = %d\n    maxUsedSpace = %d\n    minFreeSpace = \"%d%%\"\n", limit/4, limit, builderMinFreePercent)
	var config strings.Builder
	config.WriteString("# Managed by Fabo\n[worker.oci]\n  gc = true\n")
	if len(platforms) > 1 {
		quoted := make([]string, len(platforms))
		for i, platform := range platforms {
			quoted[i] = strconv.Quote(platform)
		}
		fmt.Fprintf(&config, "  platforms = [%s]\n", strings.Join(quoted, ", "))
	}
	config.WriteString("\n  [[worker.oci.gcpolicy]]\n    filters = [\"type==source.local\", \"type==exec.cachemount\", \"type==source.git.checkout\"]\n    keepDuration = \"48h\"\n    maxUsedSpace = 536870912\n")
	if settings.KeepDays != nil {
		fmt.Fprintf(&config, "\n  [[worker.oci.gcpolicy]]\n    all = true\n    keepDuration = \"%dh\"\n", *settings.KeepDays*24)
	}
	config.WriteString("\n  [[worker.oci.gcpolicy]]\n    keepDuration = \"1440h\"\n" + space)
	config.WriteString("\n  [[worker.oci.gcpolicy]]\n" + space)
	config.WriteString("\n  [[worker.oci.gcpolicy]]\n    all = true\n" + space)
	return config.String()
}

// writeBuilderConfig is called with the container operation held, before
// starting the managed BuildKit daemon on the saved writable layer.
func (e *Engine) writeBuilderConfig(c *container) error {
	settings, err := e.state.loadBuilderSettings()
	if err != nil {
		return err
	}
	config := builderWorkerConfig(settings, defaultBuilderCache(e.state.dir), e.builderPlatforms())
	config += e.buildMirror.config(e)
	if err := e.writeBuilderFile(c, "/etc", "buildkit/buildkitd.toml", []byte(config)); err != nil {
		return fmt.Errorf("write BuildKit configuration: %w", err)
	}
	if slices.Contains(e.builderPlatforms(), "linux/amd64") {
		// BuildKit runs a platform its probe rejects with the QEMU it
		// bundles, when it finds one, and Rosetta fails that probe (see
		// builderPlatforms). With a file it cannot execute in the QEMU's
		// place, amd64 steps start directly and the kernel hands them to
		// Rosetta, as for `docker run --platform linux/amd64`: several
		// times faster. The file stays in the builder's writable layer;
		// removing the builder container restores the image's QEMU.
		if err := e.writeBuilderFile(c, "/usr/bin", "buildkit-qemu-x86_64", nil); err != nil {
			return fmt.Errorf("select Rosetta for linux/amd64 builds: %w", err)
		}
	}
	return nil
}

// writeBuilderFile puts a file, not executable, into the stopped builder.
func (e *Engine) writeBuilderFile(c *container, dir, name string, data []byte) error {
	archive, err := buildFileArchive(name, 0644, data)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(e.ctx, 2*time.Minute)
	defer cancel()
	conn, closeArchive, err := e.openContainerArchive(ctx, c, guestwire.CopySpec{
		Op: guestwire.CopyIn, Path: dir, Flags: guestwire.CopyChunked | guestwire.CopyNoReplace,
	})
	if err != nil {
		return err
	}
	defer closeArchive()
	return uploadContainerArchive(conn, archive)
}
