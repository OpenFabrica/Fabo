//go:build linux || darwin

package main

import (
	"encoding/json"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestK8sSettingsAndContainerContract(t *testing.T) {
	for _, args := range [][]string{{"--lan"}, {"--lan", "maybe"}, {"--port", "80"}, {"--port", "65536"}, {"--tls-san", "a..b"}, {"--tls-san", "--bad"}, {"--tls-san", "x/y"}, {"--unknown", "x"}} {
		if _, e := k8sSettings(k8sConfig{}, args); e == nil {
			t.Fatal(args)
		}
	}
	cfg, e := k8sSettings(k8sConfig{}, []string{"--port", "6448", "--lan", "on", "--tls-san", "my-mac.local,::1,*.example.com"})
	if e != nil {
		t.Fatal(e)
	}
	spec := k8sSpec(cfg, 6450)
	raw, _ := json.Marshal(spec)
	for _, want := range []string{`"Privileged":true`, `"HostIp":"0.0.0.0"`, `"HostPort":"6450"`, `"dev.fabo.k8s":"1"`, `fabo-k8s:/var/lib/rancher/k3s`, `my-mac.local`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %s in %s", want, raw)
		}
	}
	var node k8sNode
	_ = json.Unmarshal([]byte(`{"Config":{"Labels":{"dev.fabo.k8s.port":"6448"}},"NetworkSettings":{"Ports":{"6443/tcp":[{"HostPort":"6450"}]}}}`), &node)
	if node.port() != 6450 {
		t.Fatal(node)
	}
	node.NetworkSettings.Ports = nil
	if node.port() != 6448 {
		t.Fatal(node)
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	if k8sPortFree(port, false) {
		t.Fatal("busy port accepted")
	}
	if port < 65535 {
		next, e := k8sPickPort(port, false)
		if e != nil || next <= port {
			t.Fatal(next, e)
		}
	}
}
func TestK8sIngressVersionAndExtraArgs(t *testing.T) {
	for _, args := range [][]string{{"--ingress", "maybe"}, {"--version", "bad/tag"}, {"--version", "-v1"}, {"--version", "a..b"}, {"--k3s-arg", ""}, {"--k3s-arg", "  "}, {"--k3s-arg", "a\nb"}, {"--k3s-arg"}, {"--version"}} {
		if _, e := k8sSettings(k8sConfig{}, args); e == nil {
			t.Fatal(args)
		}
	}
	tooMany := []string{}
	for range k8sMaxArgs + 1 {
		tooMany = append(tooMany, "--k3s-arg", "--debug")
	}
	if _, e := k8sSettings(k8sConfig{}, tooMany); e == nil {
		t.Fatal("too many k3s args accepted")
	}

	defaults := k8sConfig{SAN: []string{}}
	if got := k8sMade(defaults); got != `[false,[],6443,`+mustJSON(t, k8sFolders())+`]` {
		t.Fatalf("default fingerprint changed, existing nodes would be recreated: %s", got)
	}
	if k8sMade(k8sConfig{}) != k8sMade(defaults) {
		t.Fatal("nil and empty certificate names differ")
	}
	defaultCmd := strings.Join(k8sSpec(defaults, 6443)["Cmd"].([]string), " ")
	if !strings.HasPrefix(defaultCmd, "server --disable traefik ") || k8sSpec(defaults, 6443)["Image"] != "rancher/k3s:"+k8sDefaultVersion {
		t.Fatal(defaultCmd, k8sSpec(defaults, 6443)["Image"])
	}

	cfg, e := k8sSettings(defaults, []string{"--ingress", "on", "--version", "v1.36.2-k3s1", "--k3s-arg", "--disable=servicelb", "--k3s-arg", "--kubelet-arg=max-pods=50"})
	if e != nil {
		t.Fatal(e)
	}
	if !cfg.Ingress || cfg.Version != "v1.36.2-k3s1" || !slices.Equal(cfg.K3sArgs, []string{"--disable=servicelb", "--kubelet-arg=max-pods=50"}) {
		t.Fatalf("%+v", cfg)
	}
	spec := k8sSpec(cfg, 6443)
	cmd := strings.Join(spec["Cmd"].([]string), " ")
	if strings.Contains(cmd, "traefik") || !strings.HasSuffix(cmd, "--disable=servicelb --kubelet-arg=max-pods=50") || spec["Image"] != "rancher/k3s:v1.36.2-k3s1" {
		t.Fatal(cmd, spec["Image"])
	}
	if k8sMade(cfg) == k8sMade(defaults) {
		t.Fatal("new settings do not change the node fingerprint")
	}

	joined, e := k8sSettings(defaults, []string{"--ingress=on", "--version=v1.36.2-k3s1", "--k3s-arg=--disable=servicelb", "--k3s-arg", "--kubelet-arg=max-pods=50"})
	if e != nil || !reflect.DeepEqual(joined, cfg) {
		t.Fatalf("--flag=value forms: %+v %v", joined, e)
	}
	if _, e := k8sSettings(defaults, []string{"--version=bad/tag"}); e == nil {
		t.Fatal("--version=bad/tag accepted")
	}

	kept, e := k8sSettings(cfg, []string{"--lan", "on"})
	if e != nil || !slices.Equal(kept.K3sArgs, cfg.K3sArgs) || kept.Version != cfg.Version || !kept.Ingress {
		t.Fatalf("another flag dropped saved settings: %+v %v", kept, e)
	}
	replaced, _ := k8sSettings(cfg, []string{"--k3s-arg", "--debug"})
	if !slices.Equal(replaced.K3sArgs, []string{"--debug"}) {
		t.Fatal(replaced.K3sArgs)
	}
	cleared, e := k8sSettings(cfg, []string{"--clear-k3s-args", "--version", "default", "--ingress", "off"})
	if e != nil || cleared.K3sArgs != nil || cleared.Version != "" || cleared.Ingress {
		t.Fatalf("%+v %v", cleared, e)
	}
	if k8sMade(cleared) != k8sMade(defaults) {
		t.Fatal("back to defaults does not restore the default fingerprint")
	}
	raw, _ := json.Marshal(cleared)
	if strings.Contains(string(raw), "version") || strings.Contains(string(raw), "k3s_args") || strings.Contains(string(raw), "ingress") {
		t.Fatal(string(raw))
	}
}
func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(raw)
}
func TestK8sInspectDoesNotHideServerFailure(t *testing.T) {
	for _, status := range []int{404, 500} {
		c := machineTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			w.Write([]byte(`{"message":"broken"}`))
		})
		node, e := c.k8sNode()
		if status == 404 && (node != nil || e != nil) {
			t.Fatal(node, e)
		}
		if status == 500 && (e == nil || !strings.Contains(e.Error(), "broken")) {
			t.Fatal(e)
		}
	}
}
