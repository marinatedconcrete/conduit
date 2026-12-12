package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	priv, pub := keys(t)
	_, remote := keys(t)
	enc := func(k [32]byte) string { return base64.StdEncoding.EncodeToString(k[:]) }
	path := t.TempDir() + "/key"
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(enc(priv) + "\n")
	args := []string{"-local", "192.0.2.1", "-target", "10.1.0.2:443", "-endpoint", "198.51.100.1:51820", "-peer-key", enc(remote), "-private-key-file", path}
	c, err := parse(args)
	if err != nil || c.private != priv || c.peer != remote || c.mtu != 1280 || c.listen.String() != "0.0.0.0:8443" {
		t.Fatal("defaults", err)
	}
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)
	reject := func(a []string) {
		t.Helper()
		if _, err := parse(a); err == nil {
			t.Error("accepted invalid config")
		} else {
			log.Print(err)
		}
	}
	for i := 0; i < len(args); i += 2 {
		reject(append(append([]string{}, args[:i]...), args[i+2:]...))
	}
	for flag, values := range map[string][]string{
		"-listen":           {"[::]:80", "0.0.0.0:0", "localhost:80", "255.255.255.255:80"},
		"-local":            {"::1", "0.0.0.0", "127.0.0.1", "10.1.0.2"},
		"-endpoint":         {"127.0.0.1:1", "0.0.0.0:1", "example.org:3", "192.0.2.2:65536"},
		"-target":           {"10.1.0.2:0", "0.0.0.0:2", "224.0.0.1:2", "255.255.255.255:2", "127.0.0.1:443", "[::ffff:192.0.2.1]:1", "192.0.2.01:1"},
		"-mtu":              {"575", "65473", "x"},
		"-private-key-file": {path + "-missing", t.TempDir()},
		"-peer-key":         {enc(pub), enc([32]byte{}), enc([32]byte{1}), enc(remote) + "\n", "bad"},
		"-unknown":          {enc(priv)},
	} {
		for _, value := range values {
			reject(append(args, flag, value))
		}
	}
	for _, bad := range []string{"", enc([32]byte{}), enc(priv) + "\n\n", enc(priv) + " ", enc(priv)[:43]} {
		write(bad)
		reject(args)
	}
	write(enc(priv))
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	reject(args)
	if err := os.Chmod(path, 0440); err != nil {
		t.Fatal(err)
	}
	occupied := listener(t)
	for range 2 {
		if err := Run(context.Background(), append(args, "-listen", occupied.Addr().String())); err == nil || err.Error() != "listen failed" {
			t.Fatal("collision", err)
		} else {
			log.Print(err)
		}
	}
	for _, key := range [][32]byte{priv, pub, remote} {
		if strings.Contains(logs.String(), enc(key)) || strings.Contains(logs.String(), fmt.Sprintf("%x", key)) {
			t.Error("key disclosure")
		}
	}
}
