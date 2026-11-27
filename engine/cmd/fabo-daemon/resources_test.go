//go:build linux || (darwin && cgo)

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenFabrica/Fabo/engine/internal/localengine"
)

// TestResourcesNetworkMode checks how /fabo/resources reads, keeps and
// validates the VM's network mode.
func TestResourcesNetworkMode(t *testing.T) {
	dir := t.TempDir()
	// OpenState wants a private directory.
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	state, err := localengine.OpenState(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &supervisor{state: state, vm: &vmConfiguration{
		minCPU: 1, maxCPU: 8, minMemory: 1024, maxMemory: 8192,
		settings: localengine.VMSettings{CPUs: 2, MemoryMiB: 2048},
	}}
	call := func(method, body string) (int, map[string]any) {
		t.Helper()
		w := httptest.NewRecorder()
		s.resources(w, httptest.NewRequest(method, "/fabo/resources", strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	saved := func() localengine.VMSettings {
		t.Helper()
		settings, err := state.LoadVMSettings(localengine.VMSettings{})
		if err != nil {
			t.Fatal(err)
		}
		return settings
	}

	if code, out := call(http.MethodGet, ""); code != http.StatusOK || out["network"] != "user" || out["running_network"] != "" {
		t.Fatalf("default: %d %v", code, out)
	}
	if code, out := call(http.MethodPost, `{"cpus":2,"memory_mib":2048,"network":"nat"}`); code != http.StatusOK || out["network"] != "nat" {
		t.Fatalf("switch to NAT: %d %v", code, out)
	}
	// A client that predates the setting posts only the size.
	if code, out := call(http.MethodPost, `{"cpus":4,"memory_mib":4096}`); code != http.StatusOK || out["network"] != "nat" {
		t.Fatalf("size-only post: %d %v", code, out)
	}
	if got := saved(); got.Network != "nat" || got.CPUs != 4 {
		t.Fatalf("saved %+v", got)
	}
	if code, _ := call(http.MethodPost, `{"cpus":4,"memory_mib":4096,"network":"bridged"}`); code != http.StatusBadRequest {
		t.Fatalf("unknown mode accepted: %d", code)
	}
	if got := saved(); got.Network != "nat" {
		t.Fatalf("rejected mode was saved: %+v", got)
	}
}

// TestResourcesDiskSize checks that /fabo/resources reports the data disk,
// grows it only, keeps the saved size for clients that do not post one, and
// that a boot extends the image without ever shrinking it.
func TestResourcesDiskSize(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	state, err := localengine.OpenState(dir)
	if err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(dir, "data.img")
	if err := os.WriteFile(disk, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(disk, 80<<30); err != nil {
		t.Fatal(err)
	}
	s := &supervisor{state: state, vm: &vmConfiguration{
		minCPU: 1, maxCPU: 8, minMemory: 1024, maxMemory: 8192, disk: disk,
		settings: localengine.VMSettings{CPUs: 2, MemoryMiB: 2048},
	}}
	call := func(method, body string) (int, map[string]any) {
		t.Helper()
		w := httptest.NewRecorder()
		s.resources(w, httptest.NewRequest(method, "/fabo/resources", strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, out := call(http.MethodGet, ""); code != http.StatusOK || out["disk_gb"] != 80.0 || out["min_disk_gb"] != 80.0 || out["max_disk_gb"] != 1024.0 {
		t.Fatalf("default: %d %v", code, out)
	}
	if code, _ := call(http.MethodPost, `{"cpus":2,"memory_mib":2048,"disk_gb":64}`); code != http.StatusBadRequest {
		t.Fatalf("a shrink was accepted: %d", code)
	}
	if code, out := call(http.MethodPost, `{"cpus":2,"memory_mib":2048,"disk_gb":200}`); code != http.StatusOK || out["disk_gb"] != 200.0 {
		t.Fatalf("grow: %d %v", code, out)
	}
	// The window's network save and older clients post no disk size.
	if code, out := call(http.MethodPost, `{"cpus":4,"memory_mib":2048,"network":"nat"}`); code != http.StatusOK || out["disk_gb"] != 200.0 {
		t.Fatalf("post without a disk size: %d %v", code, out)
	}
	if got, err := state.LoadVMSettings(localengine.VMSettings{}); err != nil || got.DiskGB != 200 || got.CPUs != 4 {
		t.Fatalf("saved %+v %v", got, err)
	}

	// A boot grows the image before the VM opens it, even one that then
	// fails to start.
	s.ctx = t.Context()
	s.startGuest = func(context.Context, guestOptions) (guestConnection, error) {
		return guestConnection{}, errors.New("no hypervisor in tests")
	}
	if err := s.wake(false); err == nil {
		t.Fatal("the failing boot succeeded")
	}
	if got := diskGB(disk); got != 200 {
		t.Fatalf("grown to %d GiB", got)
	}
	if err := growDisk(disk, 100); err != nil {
		t.Fatal(err)
	}
	if got := diskGB(disk); got != 200 {
		t.Fatalf("a smaller size shrank the disk to %d GiB", got)
	}
	if code, out := call(http.MethodGet, ""); code != http.StatusOK || out["min_disk_gb"] != 200.0 {
		t.Fatalf("after growing: %d %v", code, out)
	}

	// A VM without a data disk reports no disk size and refuses one.
	s.vm.disk = ""
	if code, out := call(http.MethodGet, ""); code != http.StatusOK || out["disk_gb"] != nil {
		t.Fatalf("no disk: %d %v", code, out)
	}
	if code, _ := call(http.MethodPost, `{"cpus":4,"memory_mib":2048,"disk_gb":300}`); code != http.StatusBadRequest {
		t.Fatalf("a disk size was accepted without a disk: %d", code)
	}
}
