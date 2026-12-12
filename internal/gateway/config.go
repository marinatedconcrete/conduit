package gateway

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"flag"
	"io"
	"net/netip"
	"os"
	"strings"
)

func unicast(a netip.Addr) bool {
	return a.Is4() && a.IsGlobalUnicast() && a.As4()[0] != 0 && a.As4()[0] < 240
}

func parse(args []string) (config, error) {
	var c config
	f := flag.NewFlagSet("wg-tcp-gateway", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	listen := f.String("listen", "0.0.0.0:8443", "")
	local := f.String("local", "", "")
	endpoint := f.String("endpoint", "", "")
	peer := f.String("peer-key", "", "")
	path := f.String("private-key-file", "", "")
	target := f.String("target", "", "")
	f.IntVar(&c.mtu, "mtu", 1280, "")
	if f.Parse(args) != nil || f.NArg() != 0 {
		return c, errors.New("invalid command line")
	}
	if c.mtu < 576 || c.mtu > 65472 {
		return c, errors.New("invalid MTU")
	}
	c.listen, _ = netip.ParseAddrPort(*listen)
	a := c.listen.Addr()
	if c.listen.Port() == 0 || !a.Is4() || (!a.IsUnspecified() && !a.IsLoopback() && !unicast(a)) {
		return c, errors.New("invalid listen address")
	}
	c.local, _ = netip.ParseAddr(*local)
	if !unicast(c.local) {
		return c, errors.New("invalid local address")
	}
	c.endpoint, _ = netip.ParseAddrPort(*endpoint)
	if !unicast(c.endpoint.Addr()) || c.endpoint.Port() == 0 {
		return c, errors.New("invalid peer endpoint")
	}
	c.target, _ = netip.ParseAddrPort(*target)
	if !unicast(c.target.Addr()) || c.target.Port() == 0 || c.target.Addr() == c.local {
		return c, errors.New("invalid target")
	}
	if !decode(*peer, &c.peer) {
		return c, errors.New("invalid peer key")
	}
	if !readKey(*path, &c.private) {
		return c, errors.New("invalid private key file")
	}
	curve := ecdh.X25519()
	sk, _ := curve.NewPrivateKey(c.private[:])
	pk, _ := curve.NewPublicKey(c.peer[:])
	if _, err := sk.ECDH(pk); err != nil || sk.PublicKey().Equal(pk) {
		return c, errors.New("invalid peer key")
	}
	return c, nil
}

func decode(s string, key *[32]byte) bool {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != 32 || base64.StdEncoding.EncodeToString(b) != s || bytes.Equal(b, make([]byte, 32)) {
		return false
	}
	copy(key[:], b)
	return true
}

func readKey(path string, key *[32]byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0137 != 0 {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(f, 46))
	return err == nil && decode(strings.TrimSuffix(string(b), "\n"), key)
}
