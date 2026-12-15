//go:build windows || linux

package vpn

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"runtime"
	"sync/atomic"
	"syscall"

	"TomorrowClient/internal/model"
	"TomorrowClient/internal/xray"
	"github.com/xtls/xray-core/transport/internet"
)

type runner interface{ stop() }
type runnerFunc func()

func (f runnerFunc) stop() { f() }

// Xray's native automatic TUN binder registers another global controller on
// each Start. Register once and change the selected interface atomically so
// reconnects cannot leave a previous interface attached to new sockets.
var uplink atomic.Pointer[net.Interface]

func init() {
	_ = internet.RegisterDialerController(func(network, address string, conn syscall.RawConn) error {
		iface := uplink.Load()
		if iface == nil {
			return nil
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		return bindTunnelSocket(iface, network, host, conn)
	})
}

func startCore(p model.Profile, s model.AppSettings, logs *LogSink) (runner, error) {
	name := defaultInterface()
	if name == "" {
		return nil, fmt.Errorf("не найден внешний сетевой адаптер для Xray")
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, fmt.Errorf("внешний адаптер %s: %w", name, err)
	}
	options, err := systemTunnelOptions(s)
	if err != nil {
		return nil, err
	}
	cfg, err := xray.BuildTunnel(p, s, options)
	if err != nil {
		return nil, fmt.Errorf("настройки Xray TUN: %w", err)
	}
	if err := ensureRouteData(s); err != nil {
		return nil, err
	}

	uplink.Store(iface)
	core, err := startXray(cfg, logs)
	if err != nil {
		uplink.Store(nil)
		return nil, err
	}
	return runnerFunc(func() { core.stop(); uplink.Store(nil) }), nil
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func Preview(p model.Profile, s model.AppSettings) (string, error) {
	options, err := systemTunnelOptions(s)
	if err != nil {
		options = xray.TunnelOptions{Platform: runtime.GOOS}
	}
	data, err := xray.BuildTunnel(p, s, options)
	return string(data), err
}
