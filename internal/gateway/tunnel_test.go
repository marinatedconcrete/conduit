package gateway

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func keys(t testing.TB) ([32]byte, [32]byte) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return [32]byte(k.Bytes()), [32]byte(k.PublicKey().Bytes())
}

func fixture(t testing.TB) (config, *tunnel, net.Listener) {
	priv, pub := keys(t)
	other, remote := keys(t)
	local := netip.MustParseAddr("192.0.2.1")
	target := netip.MustParseAddr("192.0.2.2")
	peer, err := openTunnel(config{local: target, target: netip.AddrPortFrom(local, 1), private: other, peer: pub, mtu: 1280})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(peer.close)
	state, err := peer.dev.IpcGet()
	if err != nil {
		t.Fatal("peer status")
	}
	_, rest, _ := strings.Cut(state, "listen_port=")
	port, _, _ := strings.Cut(rest, "\n")
	ln, err := peer.stack.ListenTCPAddrPort(netip.AddrPortFrom(target, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return config{local: local, target: netip.MustParseAddrPort(ln.Addr().String()), endpoint: netip.MustParseAddrPort("127.0.0.1:" + port), private: priv, peer: remote, mtu: 1280}, peer, ln
}

func TestTunnel(t *testing.T) {
	cfg, _, ln := fixture(t)
	tun, err := openTunnel(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer tun.close()
	go func() {
		c, e := ln.Accept()
		if e != nil {
			return
		}
		defer func() { _ = c.Close() }()
		_, _ = io.Copy(c, c)
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, err := tun.stack.DialContextTCPAddrPort(ctx, cfg.target)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = c.Write([]byte("test"))
	_ = c.CloseWrite()
	b, err := io.ReadAll(c)
	if err != nil || string(b) != "test" {
		t.Fatal("round trip", err)
	}
}
