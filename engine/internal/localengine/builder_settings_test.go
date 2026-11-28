//go:build linux || darwin

package localengine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestBuilderSettingsPatchPersistsAndOverridesApply(t *testing.T) {
	t.Setenv("FABO_BUILD_CACHE_GB", "8")
	t.Setenv("FABO_BUILDER_IDLE_SECS", "0")
	state := &State{dir: t.TempDir()}
	e := &Engine{state: state}
	post := func(body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		e.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/fabo/builder", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("status %d, expected %d: %s", w.Code, status, w.Body.String())
		}
		return w
	}
	post(`{"cache_gb":3,"idle_secs":42}`, http.StatusOK)
	post(`{"cache_gb":6,"idle_secs":604801}`, http.StatusBadRequest)
	w := post(`{"cache_gb":null}`, http.StatusOK)
	var report struct {
		CacheGB    *uint64 `json:"cache_gb"`
		CacheLimit uint64  `json:"cache_limit"`
		IdleSecs   uint64  `json:"idle_secs"`
		Overridden bool
	}
	if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.CacheGB != nil || report.CacheLimit != 8*builderGiB || report.IdleSecs != 0 || !report.Overridden {
		t.Fatalf("unexpected effective settings: %s", w.Body.String())
	}
	saved, err := state.loadBuilderSettings()
	if err != nil || saved.CacheGB != nil || saved.IdleSecs == nil || *saved.IdleSecs != 42 {
		t.Fatalf("partial or rejected update changed the saved timeout: %+v, %v", saved, err)
	}
}

func TestBuilderWorkerConfig(t *testing.T) {
	gb := uint64(8)
	config := builderWorkerConfig(builderSettings{CacheGB: &gb}, 20*builderGiB, []string{"linux/arm64", "linux/amd64"})
	for _, want := range []string{
		"  platforms = [\"linux/arm64\", \"linux/amd64\"]\n",
		"    maxUsedSpace = 8589934592\n", "    reservedSpace = 2147483648\n", "    minFreeSpace = \"10%\"\n",
		"    keepDuration = \"1440h\"\n",
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("missing %q in:\n%s", want, config)
		}
	}
	if strings.Count(config, "[[worker.oci.gcpolicy]]") != 4 {
		t.Fatalf("expected BuildKit's four default rules:\n%s", config)
	}
	days := uint64(30)
	aged := builderWorkerConfig(builderSettings{KeepDays: &days}, 20*builderGiB, []string{"linux/arm64"})
	if strings.Contains(aged, "platforms") || strings.Count(aged, "[[worker.oci.gcpolicy]]") != 5 ||
		!strings.Contains(aged, "  [[worker.oci.gcpolicy]]\n    all = true\n    keepDuration = \"720h\"\n\n") {
		t.Fatalf("age rule or native-only platforms wrong:\n%s", aged)
	}
}

func TestBuilderKeepDaysAndPlatforms(t *testing.T) {
	e := &Engine{state: &State{dir: t.TempDir()}, rosetta: true}
	post := func(body string) (int, map[string]any) {
		t.Helper()
		w := httptest.NewRecorder()
		e.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/fabo/builder", strings.NewReader(body)))
		var report map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &report)
		return w.Code, report
	}
	if code, _ := post(`{"keep_days":3651}`); code != http.StatusBadRequest {
		t.Fatalf("keep_days above the range: %d", code)
	}
	code, report := post(`{"keep_days":14}`)
	if code != http.StatusOK || report["keep_days"] != float64(14) {
		t.Fatalf("keep_days not saved: %d %v", code, report)
	}
	// A save of another field keeps it; 0 turns it off.
	if _, report = post(`{"cache_gb":5}`); report["keep_days"] != float64(14) {
		t.Fatalf("keep_days lost by an unrelated save: %v", report)
	}
	if _, report = post(`{"keep_days":0}`); report["keep_days"] != float64(0) {
		t.Fatalf("keep_days not cleared: %v", report)
	}
	if runtime.GOARCH == "arm64" {
		if got := fmt.Sprint(report["platforms"]); got != "[linux/arm64 linux/amd64]" {
			t.Fatalf("Rosetta builder platforms: %s", got)
		}
	}
	e.rosetta = false
	if got := e.builderPlatforms(); len(got) != 1 {
		t.Fatalf("platforms without Rosetta: %v", got)
	}
}
