package vpn

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"TomorrowClient/internal/model"
	"TomorrowClient/internal/xray"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

const tunDevice = "/dev/net/tun"

// HasTunnelPrivileges reports whether this process can configure interfaces
// and routes in its network namespace.
func HasTunnelPrivileges() bool {
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	return unix.Capget(&header, &data[0]) == nil && data[0].Effective&(1<<unix.CAP_NET_ADMIN) != 0
}

func checkTunnelAccess(name string) error {
	if len(name) >= unix.IFNAMSIZ {
		return fmt.Errorf("имя TUN-интерфейса должно быть короче %d байт", unix.IFNAMSIZ)
	}
	device, err := os.OpenFile(tunDevice, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("не удалось открыть %s: %w", tunDevice, err)
	}
	_ = device.Close()
	if !HasTunnelPrivileges() {
		return fmt.Errorf("для создания TUN-интерфейса в Linux требуется CAP_NET_ADMIN")
	}
	return nil
}

// defaultInterface picks the active interface outside TomorrowClient's TUN.
func defaultInterface() string {
	if name := defaultInterfaceForFamily(netlink.FAMILY_V4); name != "" {
		return name
	}
	return defaultInterfaceForFamily(netlink.FAMILY_V6)
}

func defaultInterfaceForFamily(family int) string {
	routes, err := netlink.RouteList(nil, family)
	if err != nil {
		return ""
	}
	var name string
	var priority int
	for _, route := range routes {
		if route.LinkIndex == 0 || route.Type != unix.RTN_UNICAST || (name != "" && route.Priority >= priority) {
			continue
		}
		if route.Dst != nil {
			if ones, _ := route.Dst.Mask.Size(); ones != 0 {
				continue
			}
		}
		iface, err := net.InterfaceByIndex(route.LinkIndex)
		if err != nil || iface.Name == activeTunName.Load() || iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name, priority = iface.Name, route.Priority
	}
	return name
}

func adapterBytes() (rx, tx uint64, ok bool) {
	link, err := netlink.LinkByName(activeTunName.Load())
	if err != nil || link.Attrs().Statistics == nil {
		return 0, 0, false
	}
	stats := link.Attrs().Statistics
	return stats.RxBytes, stats.TxBytes, true
}

// PingTCP times the handshake after DNS resolution, keeping the probe outside
// the VPN when the target is external.
func PingTCP(host string, port int, timeout time.Duration) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ip, err := resolveIPv4(ctx, host)
	if err != nil {
		return 0, err
	}
	dialer := net.Dialer{}
	if name := defaultInterfaceForFamily(netlink.FAMILY_V4); name != "" && !ip.IsLoopback() {
		dialer.Control = func(_, _ string, conn syscall.RawConn) error {
			var bindErr error
			if err := conn.Control(func(fd uintptr) { bindErr = unix.BindToDevice(int(fd), name) }); err != nil {
				return err
			}
			return bindErr
		}
	}
	started := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return 0, err
	}
	rtt := time.Since(started)
	_ = conn.Close()
	return rtt, nil
}

func bindTunnelSocket(iface *net.Interface, _, _ string, conn syscall.RawConn) error {
	var bindErr error
	if err := conn.Control(func(fd uintptr) { bindErr = unix.BindToDevice(int(fd), iface.Name) }); err != nil {
		return err
	}
	return bindErr
}

func systemTunnelOptions(s model.AppSettings) (xray.TunnelOptions, error) {
	options := xray.TunnelOptions{Platform: "linux"}
	if !s.StrictRoute {
		return options, nil
	}
	resolv, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return options, fmt.Errorf("DNS системы: %w", err)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(resolv), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		addr, err := netip.ParseAddr(fields[1])
		if err != nil {
			continue
		}
		if addr.IsLoopback() {
			// A local resolver socket cannot be moved by a host route.
			// Xray hands systemd-resolved back to the OS during disconnect.
			options.SystemDNS = true
			continue
		}
		bits := 128
		if addr.Is4() {
			bits = 32
		}
		// NetworkManager can list a link-local IPv6 resolver with an interface
		// zone. It is an address route, not a local resolver socket.
		route := netip.PrefixFrom(addr.WithZone(""), bits).String()
		if !seen[route] {
			options.DNSRoutes = append(options.DNSRoutes, route)
			seen[route] = true
		}
	}
	return options, nil
}

func configureProbeCommand(*exec.Cmd) {}
