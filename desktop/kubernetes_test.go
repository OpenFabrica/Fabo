package main

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestKubernetesPollingKeepsRefreshButtonStable(t *testing.T) {
	for tab, name := range []string{"Pods", "Services"} {
		t.Run(name, func(t *testing.T) {
			f, s := newFakeEngine(t)
			k := installKube(t, f)
			s.navigate(kubernetesPage)
			s.kube.tab = tab
			observed := 0
			intercept(f, func(_ http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path == "/containers/fabo-k8s/json" {
					// The request is in flight; the synchronous test runner is
					// waiting for this response, so state is safe to render here.
					observed++
					tt := ui.NewTester(s.view, 1180, 760)
					tt.Frame()
					button, found := tt.Access("Refresh")
					if !found || button.Disabled {
						t.Error("background polling disables the Refresh button")
					}
				}
				return false
			})
			for range 3 {
				s.refresh()
			}
			if observed != 3 || len(k.commands) != 4 {
				t.Fatalf("polling stopped: observed=%d commands=%d", observed, len(k.commands))
			}
		})
	}
}

func TestKubernetesManualRefresh(t *testing.T) {
	for _, failed := range []bool{false, true} {
		name := "success"
		if failed {
			name = "failure"
		}
		t.Run(name, func(t *testing.T) {
			f, s := newFakeEngine(t)
			k := installKube(t, f)
			s.navigate(kubernetesPage)
			if failed {
				k.exit = 1
			}
			// An explicit click must bypass the automatic retry cooldown.
			s.kube.retryAt = time.Now().Add(time.Hour)
			observed := false
			intercept(f, func(_ http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path == "/containers/fabo-k8s/json" {
					observed = true
					tt := ui.NewTester(s.view, 1180, 760)
					tt.Frame()
					button, found := tt.Access("Refresh")
					if !found || !button.Disabled {
						t.Error("manual refresh must disable its button while running")
					}
				}
				return false
			})
			tt := ui.NewTester(s.view, 1180, 760)
			click(t, tt, "Refresh")
			tt.Frame()
			button, found := tt.Access("Refresh")
			if !observed || !found || button.Disabled || s.kube.loading {
				t.Fatalf("manual refresh did not settle: observed=%v button=%+v", observed, button)
			}
			if len(k.commands) != 2 || (s.kube.problem != "") != failed {
				t.Fatalf("unexpected refresh result: commands=%d problem=%q", len(k.commands), s.kube.problem)
			}
		})
	}
}

func TestKubernetesManualRefreshJoinsBackgroundRequest(t *testing.T) {
	f, s := newFakeEngine(t)
	k := installKube(t, f)
	s.navigate(kubernetesPage)
	intercept(f, func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/containers/fabo-k8s/json" {
			tt := ui.NewTester(s.view, 1180, 760)
			click(t, tt, "Refresh")
			tt.Frame()
			button, found := tt.Access("Refresh")
			if !found || !button.Disabled {
				t.Error("manual refresh must wait for the existing background request")
			}
		}
		return false
	})
	s.refresh()
	tt := ui.NewTester(s.view, 1180, 760)
	tt.Frame()
	button, found := tt.Access("Refresh")
	if !found || button.Disabled || len(k.commands) != 2 {
		t.Fatalf("refresh did not share and settle the request: button=%+v commands=%d", button, len(k.commands))
	}
}

func TestKubernetesIngressAndStorageLists(t *testing.T) {
	f, s := newFakeEngine(t)
	k := installKube(t, f)
	s.navigate(kubernetesPage)
	s.kube.tab = 2
	s.namesOK, s.names = true, nameState{On: true, Suffix: "fabo.local", HTTPS: true}
	tt := ui.NewTester(s.view, 1180, 760)
	waitDesktop(t, tt, func() bool { return tt.HasText("shop.fabo.local, *") })
	if m := has(tt, "shop", "traefik"); m != "" || tt.HasText("web-1") {
		t.Fatalf("ingress list: missing %q in %v", m, tt.Texts())
	}
	click(t, tt, "Details for shop")
	tt.Frame()
	if m := has(tt, "/ → web:8080", "/api → api:http"); m != "" {
		t.Fatalf("ingress rules: missing %q in %v", m, tt.Texts())
	}
	click(t, tt, "Open https://shop.fabo.local")
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://shop.fabo.local" {
		t.Fatalf("opened %v", urls)
	}

	delete(s.selected, kubernetesPage)
	s.kube.tab = 3
	tt.Frame()
	if m := has(tt, "data-db-0", "Bound", "2Gi"); m != "" {
		t.Fatalf("claims: missing %q in %v", m, tt.Texts())
	}
	s.kube.storageView = 1
	tt.Frame()
	if m := has(tt, "local-path", "rancher.io/local-path", "Delete", "Default"); m != "" {
		t.Fatalf("storage classes: missing %q in %v", m, tt.Texts())
	}
	k.mu.Lock()
	query := strings.Join(k.commands[0], " ")
	k.mu.Unlock()
	if !strings.Contains(query, kubernetesKindQuery) {
		t.Fatalf("query %s", query)
	}
}

func TestKubernetesSettingsKeepSavedArgumentsWithSpaces(t *testing.T) {
	_, s := newFakeEngine(t)
	s.prefsFile = filepath.Join(t.TempDir(), "desktop.json")
	if err := os.WriteFile(filepath.Join(filepath.Dir(s.prefsFile), "k8s.json"), []byte(`{"k3s_args":["--default-local-storage-path=/Users/me/K8s Data","--debug"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.loadKubernetesConfig()
	if got := s.kube.k3sArgs(); !slices.Equal(got, []string{"--default-local-storage-path=/Users/me/K8s Data", "--debug"}) {
		t.Fatalf("unchanged arguments were split: %q", got)
	}
	s.kube.extraArgs += " --kubelet-arg=max-pods=60"
	if got := s.kube.k3sArgs(); len(got) != 4 || got[3] != "--kubelet-arg=max-pods=60" {
		t.Fatalf("edited arguments: %q", got)
	}
}
