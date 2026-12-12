package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

func listener(t testing.TB) *net.TCPListener {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func start(t testing.TB, c config, l limits) (string, func()) {
	tun, err := openTunnel(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tun.close)
	ln := listener(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, tun, c, l) }()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("shutdown timed out")
		}
	})
	t.Cleanup(stop)
	return ln.Addr().String(), stop
}

func connect(t testing.TB, addr string) *net.TCPConn {
	c, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	return c.(*net.TCPConn)
}

func TestTLS(t *testing.T) {
	cfg, peer, ln := fixture(t)
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if netip.MustParseAddrPort(r.RemoteAddr).Addr() != cfg.local || r.Host != "example.com" {
			t.Error("wrong source or host")
		}
		_, _ = io.WriteString(w, "ok")
	}))
	_ = s.Listener.Close()
	s.Listener = ln
	s.StartTLS()
	defer s.Close()
	addr, _ := start(t, cfg, defaults)
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	c := tls.Client(connect(t, addr), &tls.Config{ServerName: "example.com", RootCAs: roots, MinVersion: tls.VersionTLS12})
	defer func() { _ = c.Close() }()
	if err := c.Handshake(); err != nil {
		t.Fatal(err)
	}
	if !c.ConnectionState().PeerCertificates[0].Equal(s.Certificate()) {
		t.Fatal("certificate mismatch")
	}
	_, _ = io.WriteString(c, "GET / HTTP/1.0\r\nHost: example.com\r\n\r\n")
	b, err := io.ReadAll(c)
	if err != nil || !bytes.HasSuffix(b, []byte("\r\n\r\nok")) {
		t.Fatal("TLS response", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if incoming, err := peer.stack.DialContextTCPAddrPort(ctx, netip.AddrPortFrom(cfg.local, netip.MustParseAddrPort(addr).Port())); err == nil {
		_ = incoming.Close()
		t.Fatal("peer reached listener")
	}
}

func echo(t testing.TB, ln net.Listener) {
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(20 * time.Second))
				_, _ = io.Copy(c, c)
			})
		}
	})
	t.Cleanup(func() { _ = ln.Close(); wg.Wait() })
}

func exchange(addr string, data []byte, slow bool) error {
	c, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	sent := make(chan error, 1)
	go func() {
		_, e := c.Write(data)
		if e == nil {
			e = c.(*net.TCPConn).CloseWrite()
		}
		sent <- e
	}()
	if slow {
		time.Sleep(75 * time.Millisecond)
	}
	hash := sha256.New()
	_, err = io.Copy(hash, c)
	if err != nil {
		return err
	}
	if err = <-sent; err != nil {
		return err
	}
	want := sha256.Sum256(data)
	if !bytes.Equal(hash.Sum(nil), want[:]) {
		return fmt.Errorf("hash mismatch")
	}
	return nil
}

func transfer(t testing.TB, rounds int) {
	cfg, _, ln := fixture(t)
	echo(t, ln)
	addr, _ := start(t, cfg, defaults)
	data := make([]byte, 4<<20)
	rand.Read(data)
	copy(data, "CONNECT 192.0.2.99:80 HTTP/1.1\r\n\r\n")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range rounds {
				if err := exchange(addr, data, rounds == 1); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestTransfer(t *testing.T) { transfer(t, 1) }
func BenchmarkTransfer(b *testing.B) {
	b.SetBytes(16 << 20)
	transfer(b, b.N)
}

func closed(t *testing.T, c net.Conn) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if n, err := c.Read(make([]byte, 1)); n != 0 || err == nil || os.IsTimeout(err) {
		t.Fatal("expected close", err)
	}
}

func TestLimits(t *testing.T) {
	cfg, _, ln := fixture(t)
	echo(t, ln)
	addr, stop := start(t, cfg, limits{1, time.Second, 100 * time.Millisecond, 500 * time.Millisecond})
	ready := func() *net.TCPConn {
		c := connect(t, addr)
		_, _ = c.Write([]byte{1})
		if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := ready()
	closed(t, connect(t, addr))
	closed(t, first)
	deadline := time.Now().Add(time.Second)
	for exchange(addr, []byte("reuse"), false) != nil {
		if time.Now().After(deadline) {
			t.Fatal("slot not released")
		}
		time.Sleep(10 * time.Millisecond)
	}
	active := connect(t, addr)
	time.Sleep(30 * time.Millisecond)
	stop()
	closed(t, active)
}

func TestNoFallback(t *testing.T) {
	cfg, _, _ := fixture(t)
	_, cfg.peer = keys(t)
	decoy := listener(t)
	cfg.target = netip.MustParseAddrPort(decoy.Addr().String())
	addr, _ := start(t, cfg, limits{2, 200 * time.Millisecond, time.Second, time.Second})
	c := connect(t, addr)
	_, _ = c.Write([]byte("secret"))
	closed(t, c)
	_ = decoy.SetDeadline(time.Now().Add(100 * time.Millisecond))
	if d, err := decoy.Accept(); err == nil {
		_ = d.Close()
		t.Fatal("plaintext fallback")
	} else if !os.IsTimeout(err) {
		t.Fatal(err)
	}
}

func TestRecovery(t *testing.T) {
	cfg, peer, ln := fixture(t)
	echo(t, ln)
	addr, _ := start(t, cfg, limits{2, time.Second, time.Second, time.Second})
	check := func() {
		if err := exchange(addr, []byte("ok"), false); err != nil {
			t.Fatal(err)
		}
	}
	check()
	if err := peer.dev.BindClose(); err != nil {
		t.Fatal(err)
	}
	closed(t, connect(t, addr))
	if err := peer.dev.BindUpdate(); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestCancelDial(t *testing.T) {
	cfg, _, _ := fixture(t)
	_, cfg.peer = keys(t)
	addr, stop := start(t, cfg, defaults)
	c := connect(t, addr)
	time.Sleep(50 * time.Millisecond)
	stop()
	closed(t, c)
}

func TestChurn(t *testing.T) {
	count := func() (int, int) {
		entries, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		return len(entries), runtime.NumGoroutine()
	}
	fds, routines := count()
	for range 3 {
		t.Run("cycle", func(t *testing.T) {
			cfg, _, ln := fixture(t)
			echo(t, ln)
			addr, _ := start(t, cfg, limits{64, 2 * time.Second, time.Second, time.Second})
			for range 20 {
				c := connect(t, addr)
				_ = c.SetLinger(0)
				_ = c.Close()
				if err := exchange(addr, []byte("ok"), false); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	for end := time.Now().Add(3 * time.Second); ; {
		f, g := count()
		if f <= fds+2 && g <= routines+4 {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("growth: descriptors %+d goroutines %+d", f-fds, g-routines)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestShutdownDrains(t *testing.T) {
	cfg, _, ln := fixture(t)
	echo(t, ln)
	addr, stop := start(t, cfg, limits{2, time.Second, 2 * time.Second, time.Second})
	client := connect(t, addr)
	_, _ = client.Write([]byte("a"))
	if _, err := io.ReadFull(client, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	defer func() { <-done }()
	deadline := time.Now().Add(time.Second)
	for {
		probe, err := net.DialTimeout("tcp4", addr, 100*time.Millisecond)
		if err != nil {
			break
		}
		_ = probe.Close()
		if time.Now().After(deadline) {
			t.Fatal("listener still open")
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, _ = client.Write([]byte("b"))
	_ = client.CloseWrite()
	b, err := io.ReadAll(client)
	if err != nil || string(b) != "b" {
		t.Fatal("drain failed", err)
	}
}

func TestWrongPeer(t *testing.T) {
	cfg, _, ln := fixture(t)
	echo(t, ln)
	_, cfg.peer = keys(t)
	addr, _ := start(t, cfg, limits{1, 300 * time.Millisecond, time.Second, time.Second})
	c := connect(t, addr)
	_, _ = c.Write([]byte("probe"))
	closed(t, c)
}
