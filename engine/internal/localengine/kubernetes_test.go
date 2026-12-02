//go:build linux || darwin

package localengine

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func kubernetesTestNode() *container {
	node := &container{id: "k8s0123456789", name: kubernetesName, labels: map[string]string{kubernetesLabel: "1"}, state: "running", attempt: &runAttempt{done: make(chan struct{})}}
	node.run.Network.IP = [4]byte{10, 99, 0, 2}
	return node
}

func TestKubernetesIngressNeedsALoadBalancerOnPort80(t *testing.T) {
	node := kubernetesTestNode()
	e := &Engine{containers: map[string]*container{node.id: node}}
	if _, _, found := e.kubernetesIngress(); found {
		t.Fatal("a cluster without a LoadBalancer on port 80 took the router's names")
	}
	if _, err := e.DialDomain(context.Background(), "shop.fabo.local"); !errors.Is(err, errMissing) {
		t.Fatalf("unmatched name without ingress: %v", err)
	}
	node.attempt.kubeServicePorts = map[kubernetesPort]bool{{kubernetesHTTP, "udp"}: true, {8080, "tcp"}: true}
	if _, _, found := e.kubernetesIngress(); found {
		t.Fatal("UDP or another port counted as the ingress")
	}
	node.attempt.kubeServicePorts[kubernetesPort{kubernetesHTTP, "tcp"}] = true
	address, attempt, found := e.kubernetesIngress()
	if !found || address != netip.AddrFrom4([4]byte{10, 99, 0, 2}) || attempt != node.attempt {
		t.Fatal(address, found)
	}
	node.paused = true
	if _, _, found := e.kubernetesIngress(); found {
		t.Fatal("a paused node took the router's names")
	}
	node.paused = false
	close(node.attempt.done)
	if _, err := e.dialKubernetesIngress(context.Background()); !errors.Is(err, errMissing) {
		t.Fatalf("a finished run was dialed: %v", err)
	}
	node.state = "exited"
	if _, _, found := e.kubernetesIngress(); found {
		t.Fatal("a stopped node took the router's names")
	}
}

func TestKubernetesIngressTakesOnlyLocalHostNames(t *testing.T) {
	for _, host := range []string{"shop.fabo.local", "shop.fabo.localhost:8080", "localhost", "LOCALHOST:80", "app.localhost", "127.0.0.1:80", "[::1]:80", "::1"} {
		if _, name := domainHost(host); name == "" && !isLocalHostName(host) {
			t.Errorf("%s does not reach the cluster", host)
		}
	}
	for _, host := range []string{"evil.example.com", "evil.example.com:80", "localhost.evil.com", "fabo.local"} {
		if _, name := domainHost(host); name != "" || isLocalHostName(host) {
			t.Errorf("%s reaches the cluster", host)
		}
	}
	node := kubernetesTestNode()
	node.attempt.kubeServicePorts = map[kubernetesPort]bool{{kubernetesHTTP, "tcp"}: true}
	e := &Engine{containers: map[string]*container{node.id: node}}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.DialDomain(cancelled, "evil.example.com"); !errors.Is(err, errMissing) {
		t.Fatalf("a foreign Host was passed on: %v", err)
	}
	if _, err := e.DialDomain(cancelled, "localhost"); err == nil || errors.Is(err, errMissing) {
		t.Fatalf("localhost did not reach the cluster: %v", err)
	}
}
