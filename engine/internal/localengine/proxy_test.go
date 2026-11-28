//go:build linux || darwin

package localengine

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/OpenFabrica/Fabo/engine/internal/guestwire"
	"golang.org/x/net/http/httpproxy"
)

func TestProxyPersistenceAndBypass(t *testing.T) {
	state := &State{dir: t.TempDir()}
	p, err := OpenProxy(state)
	if err != nil {
		t.Fatal(err)
	}
	request := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/fabo/proxy", strings.NewReader(body))
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w
	}
	w := request(`{"mode":"custom","http":"user:fixture@127.0.0.1:3128","no_proxy":".corp.invalid,10.0.0.0/8","containers":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("save status %d", w.Code)
	}
	if w := request(`{"mode":"custom","http":"unsupported://fixture-secret:99999"}`); w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatalf("invalid settings response status %d", w.Code)
	}
	info, err := os.Stat(filepath.Join(state.dir, "proxy.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("proxy settings are not private: %v, %v", info, err)
	}
	p, err = OpenProxy(state)
	if err != nil {
		t.Fatal(err)
	}
	env, _ := p.containerEnv(true, false, nil)
	if !slices.Contains(env, "HTTPS_PROXY=http://user:fixture@host.docker.internal:3128") {
		t.Fatal("container did not get the host proxy with HTTPS fallback")
	}
	for _, target := range []string{"https://app.corp.invalid/", "http://10.4.3.2/"} {
		proxy, err := p.proxyForRequest(httptest.NewRequest(http.MethodGet, target, nil))
		if err != nil || proxy != nil {
			t.Fatalf("bypass for %s used the proxy", target)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "https://registry.invalid/", nil)
	proxy, err := p.proxyForRequest(r)
	if err != nil || proxy == nil || proxy.Host != "127.0.0.1:3128" {
		t.Fatal("registry request did not use the saved proxy")
	}
	if w := request(`{"mode":"none","containers":true}`); w.Code != http.StatusOK {
		t.Fatal("could not disable the proxy")
	}
	proxy, err = p.proxyForRequest(r)
	env, _ = p.containerEnv(true, false, nil)
	if err != nil || proxy != nil || len(env) != 0 {
		t.Fatal("disabled proxy was still active")
	}
}

func TestSystemProxyReadsMacNetworkSettings(t *testing.T) {
	p := parseSystemProxy(`<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
  }
  HTTPEnable : 1
  HTTPProxy : proxy.invalid
  HTTPPort : 3128
  ProxyAutoConfigEnable : 1
}`)
	if p.HTTP != "http://proxy.invalid:3128" || p.HTTPS != "" || !p.PAC || !slices.Equal(p.NoProxy, []string{"*.local"}) {
		t.Fatalf("unexpected system proxy report: %+v", p)
	}
}

func TestWindowsProxySnapshotAndContainerOverrides(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://fallback.invalid:8080")
	t.Setenv("HTTPS_PROXY", "")
	p, err := OpenProxy(&State{dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	send := func(handler http.HandlerFunc, method, path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("proxy settings request returned %d, want %d", w.Code, status)
		}
		return w.Body.String()
	}
	post := func(body string) {
		t.Helper()
		send(p.ServeHTTP, http.MethodPost, "/fabo/proxy", body, http.StatusOK)
	}
	update := func(body string, status int) string {
		t.Helper()
		return send(p.UpdateWindows, http.MethodPut, "/fabo/proxy/system", body, status)
	}
	proxyFor := func(target, host string) {
		t.Helper()
		got, err := p.proxyForRequest(httptest.NewRequest(http.MethodGet, target, nil))
		if err != nil || (got == nil && host != "") || (got != nil && got.Host != host) {
			t.Fatalf("wrong proxy destination for %s", target)
		}
	}
	post(`{"mode":"system","containers":true}`)
	report := update(`{"http":"user:fixture@localhost:7892","https":null,"pac":true,"no_proxy":[".corp.invalid"],"relay":{"7892":41234}}`, http.StatusOK)
	if strings.Contains(report, "fixture") || !strings.Contains(report, `"pac":true`) {
		t.Fatal("Windows proxy report lost PAC state or exposed credentials")
	}
	proxyFor("https://registry.invalid/", "127.0.0.1:41234")
	proxyFor("https://app.corp.invalid/", "")
	env, options := p.containerEnv(false, false, []string{"HTTP_PROXY=http://explicit.invalid:8080"})
	if !slices.Contains(env, "HTTP_PROXY=http://explicit.invalid:8080") ||
		!slices.Contains(env, "HTTPS_PROXY=http://user:fixture@127.0.0.2:7892") ||
		!slices.Equal(options, []string{"fabo.windows-proxy:7892"}) {
		t.Fatal("container proxy settings did not preserve overrides and deduplicate relay ports")
	}
	joined := p.startContainerEnv(false, []string{"http_proxy=http://explicit.invalid:8080"}, containerProxyNetwork{relayOptions: options}, containerProxy{})
	if !slices.Contains(joined, "http_proxy=http://explicit.invalid:8080") ||
		!slices.Contains(joined, "HTTPS_PROXY=http://user:fixture@127.0.0.2:7892") {
		t.Fatal("joiner did not reuse the target's Windows proxy or preserve an override")
	}
	joined = p.startContainerEnv(false, nil, containerProxyNetwork{host: true}, containerProxy{})
	if !slices.Contains(joined, "HTTP_PROXY=http://user:fixture@127.0.0.1:41234") {
		t.Fatal("host-network joiner did not get the mapped WSL port")
	}
	joined = p.startContainerEnv(false, nil, containerProxyNetwork{relayOptions: []string{guestwire.WindowsProxyOption + "7893"}}, containerProxy{})
	if slices.ContainsFunc(joined, func(entry string) bool { return strings.HasPrefix(entry, "HTTP_PROXY=") }) {
		t.Fatal("joiner received a Windows proxy port absent from its network")
	}
	update(`{"http":"localhost:7892","relay":{"7892":0}}`, http.StatusBadRequest)
	proxyFor("https://registry.invalid/", "127.0.0.1:41234")
	post(`{"mode":"custom","http":"127.0.0.1:7892","containers":true}`)
	proxyFor("https://registry.invalid/", "127.0.0.1:41234")
	post(`{"mode":"none","containers":true}`)
	proxyFor("https://registry.invalid/", "")
	post(`{"mode":"system","containers":true}`)
	update(`{"http":"localhost:7892","relay":{}}`, http.StatusOK)
	proxyFor("https://registry.invalid/", "localhost:7892")
	joined = p.startContainerEnv(false, nil, containerProxyNetwork{host: true}, containerProxy{})
	if slices.ContainsFunc(joined, func(entry string) bool { return strings.HasPrefix(entry, "HTTP_PROXY=") }) {
		t.Fatal("joiner fell back to the Windows loopback address after the relay was cleared")
	}
	post(`{"mode":"custom","http":"127.0.0.1:3128","containers":true}`)
	joined = p.startContainerEnv(false, nil, containerProxyNetwork{host: true}, containerProxy{})
	if !slices.Contains(joined, "HTTP_PROXY=http://127.0.0.1:3128") {
		t.Fatal("unmapped custom loopback proxy was discarded")
	}
	post(`{"mode":"system","containers":true}`)
	update(`{"http":null,"https":null,"relay":{}}`, http.StatusOK)
	proxyFor("http://registry.invalid/", "")
}

// A request to another container on the same user network must not go to
// the host's proxy: the proxy cannot resolve the name and answers 503.
func TestContainerProxyBypassesNetworkMembers(t *testing.T) {
	state := &State{dir: t.TempDir()}
	p, err := OpenProxy(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.save(proxyConfig{Mode: "custom", HTTP: "http://user:fixture@127.0.0.1:6152", Containers: true}); err != nil {
		t.Fatal(err)
	}
	images := map[string]Image{"local": {Cmd: []string{"/bin/test"}, Env: []string{"PATH=/bin"}}}
	e := &Engine{state: state, containers: map[string]*container{}, images: images, proxy: p, remoteGuest: true}
	if err := e.createNetwork(&dockerNetwork{Name: "pharma-net"}); err != nil {
		t.Fatal(err)
	}
	if err := e.createNetwork(&dockerNetwork{Name: "other-net"}); err != nil {
		t.Fatal(err)
	}
	member := func(name, network string, aliases ...string) *container {
		t.Helper()
		id, err := e.create(name, Config{Image: "local", network: network, networkEndpoints: map[string]endpointConfig{network: {aliases: aliases}}})
		if err != nil {
			t.Fatal(err)
		}
		return e.containers[id]
	}
	executor := member("pqasmoke-executor-1", "pharma-net", "executor")
	member("pqasmoke-backend-1", "pharma-net", "pharma-backend")
	member("stranger", "other-net", "elsewhere")
	// The saved configuration holds only what the user and the image set,
	// so a commit or a later proxy change does not carry a stale address.
	if !slices.Equal(executor.run.Env, []string{"PATH=/bin"}) {
		t.Fatalf("proxy was saved into the container's configuration: %v", executor.run.Env)
	}
	names := e.proxyBypassNames(executor, "")
	for _, want := range []string{"pharma-backend", "pqasmoke-backend-1", "executor"} {
		if !slices.Contains(names, want) {
			t.Fatalf("network member %q missing from %v", want, names)
		}
	}
	if slices.Contains(names, "elsewhere") || slices.Contains(names, "stranger") {
		t.Fatalf("names of another network listed: %v", names)
	}
	network := containerProxyNetwork{}
	env := p.startContainerEnv(true, executor.run.Env, network, containerProxy{names: names})
	value := func(env []string, key string) string {
		for _, entry := range env {
			if v, ok := strings.CutPrefix(entry, key+"="); ok {
				return v
			}
		}
		return ""
	}
	uses := func(env []string, target string) bool {
		t.Helper()
		conf := httpproxy.Config{HTTPProxy: value(env, "HTTP_PROXY"), HTTPSProxy: value(env, "HTTPS_PROXY"), NoProxy: value(env, "NO_PROXY")}
		u, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		proxy, err := conf.ProxyFunc()(u)
		if err != nil {
			t.Fatal(err)
		}
		return proxy != nil
	}
	if value(env, "HTTP_PROXY") != "http://user:fixture@host.docker.internal:6152" || value(env, "NO_PROXY") != value(env, "no_proxy") {
		t.Fatalf("unexpected injected proxy: %v", env)
	}
	for _, target := range []string{"http://pharma-backend:5001/api", "http://pqasmoke-backend-1:5001/", "http://172.20.0.3:5001/", "http://10.89.1.4/", "http://192.168.5.2/", "http://[::1]:80/", "http://printer.local/", "http://host.docker.internal:8080/"} {
		if uses(env, target) {
			t.Fatalf("%s is sent to the proxy; NO_PROXY=%s", target, value(env, "NO_PROXY"))
		}
	}
	if !uses(env, "https://registry.example.com/") {
		t.Fatal("public hosts no longer use the proxy")
	}
	// What the engine injected before: the same list without the members.
	if !uses(p.startContainerEnv(true, executor.run.Env, network, containerProxy{}), "http://pharma-backend:5001/api") {
		t.Fatal("the member names are not what keeps pharma-backend off the proxy")
	}
	// Explicit values win, and docker inspect can tell the two apart.
	explicit := p.startContainerEnv(true, []string{"NO_PROXY=mine", "HTTP_PROXY="}, network, containerProxy{names: names})
	if value(explicit, "NO_PROXY") != "mine" || value(explicit, "HTTP_PROXY") != "" || slices.Contains(explicit, "HTTP_PROXY=http://user:fixture@host.docker.internal:6152") {
		t.Fatalf("explicit proxy variables were replaced: %v", explicit)
	}
	injected := injectedProxy(executor.run.Env, env)
	if injected["HTTP_PROXY"] != "http://host.docker.internal:6152" || !strings.Contains(injected["NO_PROXY"], "pharma-backend") || len(injected) != 6 {
		t.Fatalf("inspect report of the injected proxy: %v", injected)
	}
	if injectedProxy(executor.run.Env, executor.run.Env) != nil {
		t.Fatal("a container without injection reports one")
	}
}

// The managed builder pulls through the proxy the daemon's own pulls use,
// whether or not other containers are given it.
func TestManagedBuilderFollowsDaemonProxy(t *testing.T) {
	p, err := OpenProxy(&State{dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.save(proxyConfig{Mode: "custom", HTTP: "http://127.0.0.1:6152"}); err != nil {
		t.Fatal(err)
	}
	if env := p.startContainerEnv(true, nil, containerProxyNetwork{}, containerProxy{}); len(env) != 0 {
		t.Fatalf("containers got the proxy without the setting: %v", env)
	}
	env := p.startContainerEnv(true, nil, containerProxyNetwork{}, containerProxy{force: true})
	if !slices.Contains(env, "HTTPS_PROXY=http://host.docker.internal:6152") {
		t.Fatalf("builder did not get the daemon's proxy: %v", env)
	}
	// A builder made before injection moved to start has the proxy of that
	// day saved; it must not shadow the current one.
	saved := []string{"PATH=/bin", "HTTP_PROXY=http://host.docker.internal:1", "https_proxy=http://host.docker.internal:1", "NO_PROXY=old"}
	env = p.startContainerEnv(true, withoutProxy(saved), containerProxyNetwork{}, containerProxy{force: true})
	if !slices.Contains(env, "PATH=/bin") || !slices.Contains(env, "HTTP_PROXY=http://host.docker.internal:6152") ||
		!slices.Contains(env, "https_proxy=http://host.docker.internal:6152") || slices.Contains(env, "NO_PROXY=old") || len(saved) != 4 {
		t.Fatalf("stale builder proxy survived: %v", env)
	}
	if err := p.save(proxyConfig{Mode: "none"}); err != nil {
		t.Fatal(err)
	}
	if env := p.startContainerEnv(true, nil, containerProxyNetwork{}, containerProxy{force: true}); len(env) != 0 {
		t.Fatalf("builder got a proxy the daemon does not use: %v", env)
	}
}
