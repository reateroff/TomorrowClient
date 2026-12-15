package vpn

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"time"

	"github.com/vishvananda/netlink"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

func resolveIPv4(ctx context.Context, host string) (net.IP, error) {
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("IPv4-адрес для %s не найден", host)
	}
	return ips[0], nil
}

func PingICMP(host string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ip, err := resolveIPv4(ctx, host)
	if err != nil {
		return 0, err
	}
	conn, err := icmp.ListenPacket("udp4", "0.0.0.0")
	if err != nil {
		return 0, fmt.Errorf("открыть ICMP-сокет: %w", err)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, err
	}
	var control *ipv4.ControlMessage
	if name := defaultInterfaceForFamily(netlink.FAMILY_V4); name != "" && !ip.IsLoopback() {
		if iface, err := net.InterfaceByName(name); err == nil {
			control = &ipv4.ControlMessage{IfIndex: iface.Index}
		}
	}
	payload := []byte("TomorrowClient")
	request := icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{Seq: 1, Data: payload}}
	body, err := request.Marshal(nil)
	if err != nil {
		return 0, err
	}
	started := time.Now()
	if _, err := conn.IPv4PacketConn().WriteTo(body, control, &net.UDPAddr{IP: ip}); err != nil {
		return 0, err
	}
	reply := make([]byte, 128)
	for {
		n, from, err := conn.ReadFrom(reply)
		if err != nil {
			return 0, err
		}
		rtt := time.Since(started)
		peer, ok := from.(*net.UDPAddr)
		if !ok || !peer.IP.Equal(ip) {
			continue
		}
		msg, err := icmp.ParseMessage(1, reply[:n])
		if err != nil || msg.Type != ipv4.ICMPTypeEchoReply {
			continue
		}
		if echo, ok := msg.Body.(*icmp.Echo); ok && echo.Seq == 1 && bytes.Equal(echo.Data, payload) {
			return rtt, nil
		}
	}
}
