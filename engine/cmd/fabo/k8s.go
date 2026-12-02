//go:build linux || darwin

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/OpenFabrica/Fabo/engine/internal/guestwire"
)

const k8sName = "fabo-k8s"
const k8sImageRepository = "rancher/k3s"
const k8sDefaultVersion = "v1.37.1-k3s1"
const k8sPortLabel = "dev.fabo.k8s.port"
const k8sConfigLabel = "dev.fabo.k8s.config"
const k8sUsage = "usage: fabo k8s start [--use] | stop | status | delete | set [--lan on|off] [--tls-san NAME,…] [--port N] [--ingress on|off] [--version TAG|default] [--k3s-arg ARG]… [--clear-k3s-args]"
const k8sMaxArgs = 64
const k8sMaxArgBytes = 512

type k8sConfig struct {
	LAN     bool     `json:"lan"`
	SAN     []string `json:"tls_san"`
	Port    int      `json:"port,omitempty"`
	Ingress bool     `json:"ingress,omitempty"`
	Version string   `json:"version,omitempty"`
	K3sArgs []string `json:"k3s_args,omitempty"`
}

func (c k8sConfig) version() string {
	if c.Version == "" {
		return k8sDefaultVersion
	}
	return c.Version
}

func (c k8sConfig) image() string {
	return k8sImageRepository + ":" + c.version()
}

func (c k8sConfig) summary() string {
	san, args, ingress := "none", "none", "off"
	if len(c.SAN) > 0 {
		san = strings.Join(c.SAN, ", ")
	}
	if len(c.K3sArgs) > 0 {
		args = strings.Join(c.K3sArgs, " ")
	}
	if c.Ingress {
		ingress = "on (Traefik)"
	}
	return fmt.Sprintf("API server port %d; LAN %t; extra certificate names: %s; ingress %s; k3s %s; extra k3s args: %s", c.port(), c.LAN, san, ingress, c.version(), args)
}

func (c k8sConfig) port() int {
	if c.Port == 0 {
		return 6443
	}
	return c.Port
}

type k8sNode struct {
	State struct {
		Running bool
		Status  string
	}
	Config          struct{ Labels map[string]string }
	NetworkSettings struct {
		Ports map[string][]struct{ HostPort string }
	}
}

func (n k8sNode) port() int {
	if ports := n.NetworkSettings.Ports["6443/tcp"]; len(ports) > 0 {
		if port, e := strconv.Atoi(ports[0].HostPort); e == nil && port > 0 {
			return port
		}
	}
	port, _ := strconv.Atoi(n.Config.Labels[k8sPortLabel])
	if port == 0 {
		return 6443
	}
	return port
}
func validK8sSAN(s string) bool {
	if net.ParseIP(s) != nil {
		return true
	}
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(strings.TrimPrefix(s, "*."), ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range []byte(label) {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
func validK8sVersion(tag string) bool {
	if tag == "" || len(tag) > 128 || strings.EqualFold(tag, "default") || strings.Contains(tag, "..") || !isASCIIAlphanumeric(tag[0]) {
		return false
	}
	for _, c := range []byte(tag) {
		if !isASCIIAlphanumeric(c) && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}
func isASCIIAlphanumeric(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
func validK3sArg(arg string) bool {
	if strings.TrimSpace(arg) == "" || len(arg) > k8sMaxArgBytes {
		return false
	}
	for _, r := range arg {
		if r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 {
			return false
		}
	}
	return true
}
func parseK8sSwitch(flag, value string) (bool, error) {
	switch value {
	case "on", "true", "1":
		return true, nil
	case "off", "false", "0":
		return false, nil
	}
	return false, fmt.Errorf("%s requires on or off", flag)
}
func k8sSettings(before k8sConfig, args []string) (k8sConfig, error) {
	c := before
	var extraArgs []string
	replacesExtraArgs := false
	for len(args) > 0 {
		if flag, value, hasValue := strings.Cut(args[0], "="); hasValue && strings.HasPrefix(flag, "--") {
			args = append([]string{flag, value}, args[1:]...)
		}
		if args[0] == "--clear-k3s-args" {
			extraArgs, replacesExtraArgs = nil, true
			args = args[1:]
			continue
		}
		if len(args) < 2 {
			return c, errors.New(k8sUsage)
		}
		switch args[0] {
		case "--lan", "--ingress":
			on, e := parseK8sSwitch(args[0], args[1])
			if e != nil {
				return c, e
			}
			if args[0] == "--lan" {
				c.LAN = on
			} else {
				c.Ingress = on
			}
		case "--version":
			switch {
			case args[1] == "" || strings.EqualFold(args[1], "default"):
				c.Version = ""
			case validK8sVersion(args[1]):
				c.Version = args[1]
			default:
				return c, fmt.Errorf("invalid k3s version tag %q: expected an image tag such as %s, or default", args[1], k8sDefaultVersion)
			}
		case "--k3s-arg":
			if !validK3sArg(args[1]) {
				return c, fmt.Errorf("invalid --k3s-arg %q: it must be non-empty, free of control characters and at most %d bytes", args[1], k8sMaxArgBytes)
			}
			if len(extraArgs) >= k8sMaxArgs {
				return c, fmt.Errorf("too many --k3s-arg values (at most %d)", k8sMaxArgs)
			}
			extraArgs, replacesExtraArgs = append(extraArgs, args[1]), true
		case "--port":
			n, e := strconv.Atoi(args[1])
			if e != nil || n < 1024 || n > 65535 {
				return c, errors.New("the API server port must be from 1024 to 65535")
			}
			c.Port = n
			if n == 6443 {
				c.Port = 0
			}
		case "--tls-san":
			c.SAN = []string{}
			for _, s := range strings.Split(args[1], ",") {
				s = strings.TrimSpace(s)
				if s == "" {
					continue
				}
				if !validK8sSAN(s) {
					return c, fmt.Errorf("not an IP address or domain name: %s", s)
				}
				c.SAN = append(c.SAN, s)
			}
		default:
			return c, errors.New(k8sUsage)
		}
		args = args[2:]
	}
	if replacesExtraArgs {
		c.K3sArgs = extraArgs
	}
	return c, nil
}
func k8sFolders() []string {
	dirs := []string{"/home", "/mnt", "/media"}
	if runtime.GOOS == "darwin" {
		dirs = []string{"/Users", "/Volumes"}
	}
	out := []string{}
	for _, p := range dirs {
		if s, e := os.Stat(p); e == nil && s.IsDir() {
			out = append(out, p)
		}
	}
	return out
}
func k8sMade(c k8sConfig) string {
	san := c.SAN
	if san == nil {
		san = []string{}
	}
	made := []any{c.LAN, san, c.port(), k8sFolders()}
	if c.Ingress || c.Version != "" || len(c.K3sArgs) > 0 {
		extraArgs := c.K3sArgs
		if extraArgs == nil {
			extraArgs = []string{}
		}
		made = append(made, c.Ingress, c.version(), extraArgs)
	}
	raw, _ := json.Marshal(made)
	return string(raw)
}
func k8sPortFree(port int, lan bool) bool {
	conn, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond)
	if e == nil {
		conn.Close()
		return false
	}
	host := "127.0.0.1"
	if lan {
		host = "0.0.0.0"
	}
	l, e := net.Listen("tcp4", fmt.Sprintf("%s:%d", host, port))
	if e != nil {
		return false
	}
	l.Close()
	return true
}
func k8sPickPort(want int, lan bool) (int, error) {
	for p := want; p <= min(want+20, 65535); p++ {
		if k8sPortFree(p, lan) {
			return p, nil
		}
	}
	return 0, fmt.Errorf("ports %d–%d are all in use; choose another with fabo k8s set --port N", want, min(want+20, 65535))
}
func k8sSpec(c k8sConfig, port int) map[string]any {
	cmd := []string{"server"}
	if !c.Ingress {
		cmd = append(cmd, "--disable", "traefik")
	}
	cmd = append(cmd, "--tls-san", "127.0.0.1", "--tls-san", "localhost", "--write-kubeconfig-mode", "644")
	for _, s := range c.SAN {
		cmd = append(cmd, "--tls-san", s)
	}
	for _, arg := range c.K3sArgs {
		if validK3sArg(arg) {
			cmd = append(cmd, arg)
		}
	}
	binds := []string{k8sName + ":/var/lib/rancher/k3s"}
	for _, p := range k8sFolders() {
		binds = append(binds, p+":"+p)
	}
	host := "127.0.0.1"
	if c.LAN {
		host = "0.0.0.0"
	}
	return map[string]any{"Image": c.image(), "Cmd": cmd, "Hostname": "fabo", "Labels": map[string]string{"dev.fabo.k8s": "1", k8sPortLabel: strconv.Itoa(port), k8sConfigLabel: k8sMade(c)}, "ExposedPorts": map[string]any{"6443/tcp": map[string]any{}}, "HostConfig": map[string]any{"Privileged": true, "Tmpfs": map[string]string{"/run": "", "/var/run": ""}, "Binds": binds, "PortBindings": map[string]any{"6443/tcp": []map[string]string{{"HostIp": host, "HostPort": strconv.Itoa(port)}}}, "RestartPolicy": map[string]string{"Name": "unless-stopped"}}}
}
func (c *commandClient) k8sNode() (*k8sNode, error) {
	var node k8sNode
	err := c.request("GET", "/containers/"+k8sName+"/json", nil, &node)
	var api *commandError
	if errors.As(err, &api) && api.status == 404 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &node, nil
}
func (i installation) k8sConfig() (k8sConfig, error) {
	c := k8sConfig{SAN: []string{}}
	raw, e := os.ReadFile(filepath.Join(i.root(), "k8s.json"))
	if errors.Is(e, os.ErrNotExist) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	e = json.Unmarshal(raw, &c)
	if e == nil {
		if c.port() < 1024 || c.port() > 65535 {
			e = errors.New("invalid stored Kubernetes port")
		}
		for _, s := range c.SAN {
			if !validK8sSAN(s) {
				e = fmt.Errorf("invalid stored certificate name %q", s)
			}
		}
		if c.Version != "" && !validK8sVersion(c.Version) {
			e = fmt.Errorf("invalid stored k3s version %q", c.Version)
		}
	}
	return c, e
}
func k8sCommand(args []string) error {
	if len(args) == 0 {
		return errors.New(k8sUsage)
	}
	verb := args[0]
	use := len(args) == 2 && args[1] == "--use"
	switch verb {
	case "start":
		if len(args) != 1 && !use {
			return errors.New(k8sUsage)
		}
	case "stop", "status", "delete":
		if len(args) != 1 {
			return errors.New(k8sUsage)
		}
	case "set":
		if _, e := k8sSettings(k8sConfig{}, args[1:]); e != nil {
			return e
		}
	default:
		return errors.New(k8sUsage)
	}
	in, e := locate()
	if e != nil {
		return e
	}
	c, e := in.runningClient()
	if e != nil {
		return e
	}
	defer c.http.CloseIdleConnections()
	cfg, e := in.k8sConfig()
	if e != nil {
		return e
	}
	switch verb {
	case "start":
		return in.k8sStart(c, cfg, use)
	case "stop":
		if e := machineAction(c, k8sName, "stop"); e != nil {
			return e
		}
		fmt.Println("Kubernetes stopped (its state is kept; `fabo k8s start` resumes it)")
	case "delete":
		for _, path := range []string{"/containers/" + k8sName + "?force=1", "/volumes/" + k8sName} {
			if e := c.request("DELETE", path, nil, nil); e != nil {
				var api *commandError
				if !errors.As(e, &api) || api.status != 404 {
					return e
				}
			}
		}
		if _, e := updateKubeconfig(in.kubePath(), "", in.names.context, false, true); e != nil {
			return e
		}
		if e := os.Remove(filepath.Join(in.root(), "kubeconfig")); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		fmt.Println("Kubernetes deleted, with its state")
	case "status":
		node, e := c.k8sNode()
		if e != nil {
			return e
		}
		if node == nil {
			fmt.Println("Kubernetes: not created (fabo k8s start)")
			fmt.Println(cfg.summary())
			return nil
		}
		fmt.Printf("Kubernetes: %s, API on 127.0.0.1:%d\n", node.State.Status, node.port())
		fmt.Println(cfg.summary())
		if node.State.Running {
			if e := in.k8sSync(c, false, node.port()); e != nil {
				fmt.Fprintf(os.Stderr, "kubectl context not written: %v\n", e)
			}
			code, out, e := c.exec(k8sName, []string{"timeout", "-s", "KILL", "20", "kubectl", "get", "nodes", "-o", "wide"})
			if e != nil {
				return e
			}
			fmt.Print(out)
			if code != 0 {
				return fmt.Errorf("kubectl exited %d", code)
			}
		}
	case "set":
		next, e := k8sSettings(cfg, args[1:])
		if e != nil {
			return e
		}
		node, e := c.k8sNode()
		if e != nil {
			return e
		}
		if next.port() != cfg.port() && (node == nil || node.port() != next.port()) && !k8sPortFree(next.port(), next.LAN) {
			return fmt.Errorf("port %d is in use; choose another", next.port())
		}
		if next.image() != cfg.image() {
			fmt.Printf("pulling %s…\n", next.image())
			if e := c.pullImage(next.image()); e != nil {
				return fmt.Errorf("settings not saved: %w", e)
			}
		}
		raw, e := json.Marshal(next)
		if e != nil {
			return e
		}
		if e = writePrivateFile(filepath.Join(in.root(), "k8s.json"), raw); e != nil {
			return e
		}
		fmt.Println(next.summary())
		if node == nil || k8sMade(cfg) == k8sMade(next) {
			return nil
		}
		if !node.State.Running {
			fmt.Println("they apply when the cluster next starts")
			return nil
		}
		fmt.Println("recreating the node with them (the cluster's state is kept)…")
		if e = c.request("DELETE", "/containers/"+k8sName+"?force=1", nil, nil); e != nil {
			return e
		}
		return in.k8sStart(c, next, false)
	}
	return nil
}
func (i installation) runningClient() (*commandClient, error) {
	probe := socketClient(i.socket())
	defer probe.CloseIdleConnections()
	if !alive(probe) {
		return nil, errors.New("fabo daemon is not running: open Fabo.app or run `fabo daemon`")
	}
	return newCommandClient(i.socket()), nil
}
func (c *commandClient) pullImage(image string) error {
	_, query := machineImage(image)
	var raw []byte
	if e := c.request("POST", "/images/create?"+query.Encode(), nil, &raw); e != nil {
		return e
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	for dec.More() {
		var step struct{ Error string }
		if e := dec.Decode(&step); e != nil {
			return e
		}
		if step.Error != "" {
			return errors.New(step.Error)
		}
	}
	return nil
}
func (i installation) k8sStart(c *commandClient, cfg k8sConfig, use bool) error {
	started := time.Now()
	node, e := c.k8sNode()
	if e != nil {
		return e
	}
	if node != nil && !node.State.Running {
		made, has := node.Config.Labels[k8sConfigLabel]
		stale := has && made != k8sMade(cfg) || !has && node.port() != cfg.port()
		if stale || !k8sPortFree(node.port(), cfg.LAN) {
			fmt.Printf("pulling %s…\n", cfg.image())
			if e := c.pullImage(cfg.image()); e != nil {
				return e
			}
			if e := c.request("DELETE", "/containers/"+k8sName+"?force=1", nil, nil); e != nil {
				return e
			}
			node = nil
		}
	} else if node == nil {
		fmt.Printf("pulling %s…\n", cfg.image())
		if e := c.pullImage(cfg.image()); e != nil {
			return e
		}
	}
	if node == nil {
		port, e := k8sPickPort(cfg.port(), cfg.LAN)
		if e != nil {
			return e
		}
		if port != cfg.port() {
			fmt.Printf("port %d is in use; the API server takes %d\n", cfg.port(), port)
		}
		if e := c.request("POST", "/containers/create?name="+k8sName, k8sSpec(cfg, port), nil); e != nil {
			return e
		}
	}
	if e := machineAction(c, k8sName, "start"); e != nil {
		return e
	}
	written, e := k8sHostNames(c)
	if e != nil {
		fmt.Fprintf(os.Stderr, "pods may not resolve host.docker.internal: %v\n", e)
	}
	fmt.Println("waiting for the node…")
	deadline := time.Now().Add(180 * time.Second)
	for {
		code, out, e := c.exec(k8sName, []string{"timeout", "-s", "KILL", "20", "kubectl", "get", "nodes", "--no-headers"})
		fields := strings.Fields(out)
		if e == nil && code == 0 && len(fields) > 1 && fields[1] == "Ready" {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the node was not ready after 3 minutes; see fabo logs %s", k8sName)
		}
		time.Sleep(time.Second)
	}
	if written {
		if e := k8sRestartDNS(c); e != nil {
			fmt.Fprintf(os.Stderr, "pods may not resolve host.docker.internal until CoreDNS restarts: %v\n", e)
		}
	}
	node, e = c.k8sNode()
	if e != nil {
		return e
	}
	if node == nil {
		return errors.New("Kubernetes node disappeared")
	}
	if e := i.k8sSync(c, use, node.port()); e != nil {
		return e
	}
	fmt.Printf("Kubernetes is ready in %.0f s, API on 127.0.0.1:%d: kubectl --context %s get nodes\n", time.Since(started).Seconds(), node.port(), i.names.context)
	return nil
}
func (i installation) k8sSync(c *commandClient, use bool, port int) error {
	code, raw, e := c.exec(k8sName, []string{"cat", "/etc/rancher/k3s/k3s.yaml"})
	if e != nil {
		return e
	}
	if code != 0 {
		return errors.New("could not read the cluster's kubeconfig")
	}
	ours, e := kubeFromK3s(raw, i.names.context, port)
	if e != nil {
		return e
	}
	if e := writePrivateFile(filepath.Join(i.root(), "kubeconfig"), []byte(ours)); e != nil {
		return e
	}
	changed, e := updateKubeconfig(i.kubePath(), ours, i.names.context, use, false)
	if e != nil {
		return e
	}
	if changed {
		fmt.Printf("kubectl context `%s` written to %s\n", i.names.context, i.kubePath())
	}
	return nil
}
func k8sHostNames(c *commandClient) (bool, error) {
	// Match the guest's host address, not the node's bridge gateway.
	manifest := `# Written by Fabo: pods resolve the host's names.
apiVersion: v1
kind: ConfigMap
metadata:
  name: coredns-custom
  namespace: kube-system
data:
  fabo-host.server: |
    host.docker.internal:53 host.fabo.internal:53 gateway.docker.internal:53 {
        hosts {
            ` + guestwire.HostRelayAddress + ` host.docker.internal host.fabo.internal gateway.docker.internal
        }
    }
`
	script := `set -e; d=/var/lib/rancher/k3s/server/manifests; f=$d/fabo-host-names.yaml; mkdir -p $d; printf '%s' "$1" > $d/.fabo-host-names.tmp; if cmp -s $d/.fabo-host-names.tmp $f; then rm -f $d/.fabo-host-names.tmp; else mv $d/.fabo-host-names.tmp $f; echo written; fi`
	code, out, e := c.exec(k8sName, []string{"sh", "-c", script, "sh", manifest})
	if e != nil {
		return false, e
	}
	if code != 0 {
		return false, fmt.Errorf("could not write host names manifest: %s", out)
	}
	return strings.Contains(out, "written"), nil
}
func k8sRestartDNS(c *commandClient) error {
	script := `k='kubectl -n kube-system'; for i in $(seq 90); do if $k get configmap coredns-custom -o name >/dev/null 2>&1 && $k get deployment coredns -o name >/dev/null 2>&1; then exec $k rollout restart deployment coredns; fi; sleep 1; done; echo 'the coredns-custom ConfigMap was not applied in 90 s'; exit 1`
	code, out, e := c.exec(k8sName, []string{"timeout", "-s", "KILL", "110", "sh", "-c", script})
	if e != nil {
		return e
	}
	if code != 0 {
		return errors.New(strings.TrimSpace(out))
	}
	return nil
}
