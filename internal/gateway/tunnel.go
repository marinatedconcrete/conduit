package gateway

import (
	"errors"
	"fmt"
	"net/netip"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

type config struct {
	listen, endpoint, target netip.AddrPort
	local                    netip.Addr
	private, peer            [32]byte
	mtu                      int
}

type tunnel struct {
	dev   *device.Device
	stack *netstack.Net
}

func openTunnel(c config) (*tunnel, error) {
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{c.local}, nil, c.mtu)
	if err != nil {
		return nil, errors.New("stack setup failed")
	}
	d := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	settings := fmt.Sprintf("private_key=%x\npublic_key=%x\nallowed_ip=%s/32\n", c.private, c.peer, c.target.Addr())
	if c.endpoint.IsValid() {
		settings += "endpoint=" + c.endpoint.String() + "\n"
	}
	if d.IpcSet(settings) != nil || d.Up() != nil {
		(&tunnel{d, stack}).close()
		return nil, errors.New("tunnel setup failed")
	}
	return &tunnel{d, stack}, nil
}

// Stop UDP receivers before the device closes the netstack packet channel.
func (t *tunnel) close() {
	_ = t.dev.Down()
	t.dev.Close()
}
