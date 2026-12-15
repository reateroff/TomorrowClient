//go:build windows

package vpn

import (
	"TomorrowClient/internal/model"
	"TomorrowClient/internal/xray"
	"math"
	"net"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// defaultInterface returns the friendly name of the adapter carrying the IPv4
// default route, skipping the app's own TUN adapter — the physical network the
// proxy's own connections must leave through. Empty when there is none.
func defaultInterface() string {
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return ""
	}
	best, bestMetric := "", uint32(math.MaxUint32)
	for i := range rows {
		r := &rows[i]
		if r.DestinationPrefix.PrefixLength != 0 {
			continue
		}
		iface, err := r.InterfaceLUID.Interface()
		if err != nil || iface.OperStatus != winipcfg.IfOperStatusUp {
			continue
		}
		alias := iface.Alias()
		if alias == activeTunName.Load() {
			continue
		}
		// Windows ranks routes by route metric plus interface metric.
		metric := r.Metric
		if ipif, err := r.InterfaceLUID.IPInterface(windows.AF_INET); err == nil {
			metric += ipif.Metric
		}
		if metric < bestMetric {
			best, bestMetric = alias, metric
		}
	}
	return best
}

func checkTunnelAccess(string) error { return nil }

func bindTunnelSocket(iface *net.Interface, network, host string, conn syscall.RawConn) error {
	ip := net.ParseIP(host)
	if ip != nil && ip.To4() == nil || strings.HasSuffix(network, "6") {
		var bindErr error
		if err := conn.Control(func(fd uintptr) {
			bindErr = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, ipUnicastIf, iface.Index)
		}); err != nil {
			return err
		}
		return bindErr
	}
	return bindToInterface(iface.Index)(network, host, conn)
}

func systemTunnelOptions(model.AppSettings) (xray.TunnelOptions, error) {
	return xray.TunnelOptions{Platform: "windows"}, nil
}

func configureProbeCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
