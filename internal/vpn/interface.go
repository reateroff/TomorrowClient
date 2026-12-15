//go:build windows || linux

package vpn

import (
	"net"
	"strings"

	"TomorrowClient/internal/model"
)

// bindInterface is the adapter a core should bind the connection to p's
// server to. Loopback servers — a local proxy chained in front — get none:
// binding a socket to a physical adapter makes loopback unreachable from it.
func bindInterface(p model.Profile) string {
	host := strings.Trim(p.Address, "[]")
	if strings.EqualFold(host, "localhost") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return ""
	}
	return defaultInterface()
}
