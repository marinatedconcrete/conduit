package gateway

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestKind runs as the client and the remote peer in a disposable Kind pod.
func TestKind(t *testing.T) {
	ip := os.Getenv("CONDUIT_TEST_POD_IP")
	if ip == "" {
		t.Skip("requires the Kind fixture pod")
	}
	cfg, peer, ln := fixture(t)
	release := make(chan struct{})
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if netip.MustParseAddrPort(r.RemoteAddr).Addr() != cfg.local || r.TLS.ServerName != "example.com" || r.Host != "example.com" {
			http.Error(w, "unexpected tunnel source or hostname", http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/drain" {
			w.WriteHeader(http.StatusOK)
			if err := http.NewResponseController(w).Flush(); err != nil {
				return
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = io.WriteString(w, "through WireGuard")
	}))
	_ = s.Listener.Close()
	s.Listener = ln
	s.StartTLS()
	defer s.Close()

	// Pass the generated settings to kubectl through the pod's memory volume.
	encode := base64.StdEncoding.EncodeToString
	settings := fmt.Sprintf("LOCAL_IP=%s\nTARGET=%s\nPEER_ENDPOINT=%s:%d\nPEER_PUBLIC_KEY=%s\nMTU=%d\n",
		cfg.local, cfg.target, ip, cfg.endpoint.Port(), encode(cfg.peer[:]), cfg.mtu)
	writeFixture(t, "key", encode(cfg.private[:]))
	writeFixture(t, "config", settings)
	writeFixture(t, "ready", "")

	// Use the test server's trust roots. Only the TCP destination changes.
	client := s.Client()
	client.Timeout = 15 * time.Second
	tr := client.Transport.(*http.Transport)
	tr.DisableKeepAlives = true
	tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp4", "conduit:443")
	}
	deadline := time.Now().Add(2 * time.Minute)
	for {
		resp, err := client.Get("https://example.com/")
		if err == nil {
			checkResponse(t, resp)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
	}
	t.Log("HTTPS through the ClusterIP passed")
	if err := peer.dev.BindClose(); err != nil {
		t.Fatal(err)
	}
	// Require a successful Service connection followed by a failed tunnel dial.
	c, err := net.DialTimeout("tcp4", "conduit:443", 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(15 * time.Second))
	_, err = c.Read(make([]byte, 1))
	_ = c.Close()
	if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("expected closed stream during outage, got %v", err)
	}
	if err := peer.dev.BindUpdate(); err != nil {
		t.Fatal(err)
	}
	resp, err := client.Get("https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	checkResponse(t, resp)
	t.Log("peer outage and recovery passed")

	resp, err = client.Get("https://example.com/drain")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	writeFixture(t, "draining", "")
	// Wait for the original pod to stop accepting TCP before finishing the body.
	timeout := time.After(12 * time.Second)
	for {
		select {
		case <-timeout:
			t.Fatal("listener remained open during termination")
		case <-time.After(100 * time.Millisecond):
		}
		addr, err := os.ReadFile("/tmp/listener")
		if err != nil {
			continue
		}
		probe, err := net.DialTimeout("tcp4", strings.TrimSpace(string(addr)), time.Second)
		if errors.Is(err, syscall.ECONNREFUSED) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		_ = probe.Close()
	}
	close(release)
	checkResponse(t, resp)
	t.Log("active response drained after listener shutdown")
}

func writeFixture(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile("/tmp/"+name, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func checkResponse(t *testing.T, resp *http.Response) {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || string(data) != "through WireGuard" {
		t.Fatalf("unexpected HTTPS response: status %d, read error %v", resp.StatusCode, err)
	}
}
