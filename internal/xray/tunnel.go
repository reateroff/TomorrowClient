package xray

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"TomorrowClient/internal/model"
)

const tunTag = "tun"
const TunDNS = "172.19.0.2"

// TunnelOptions describe OS-specific routing of the system resolver.
type TunnelOptions struct {
	Platform  string
	SystemDNS bool
	DNSRoutes []string
}

// BuildTunnel runs the TUN inbound, DNS and proxy in the same Xray instance.
func BuildTunnel(p model.Profile, s model.AppSettings, o TunnelOptions) ([]byte, error) {
	proxy, err := Outbound(p, "")
	if err != nil {
		return nil, err
	}
	if s.MTU < 0 || s.MTU > 65535 || (s.MTU > 0 && s.IPv6 && s.MTU < 1280) {
		return nil, fmt.Errorf("некорректный MTU для TUN")
	}
	strategy := "UseIPv4"
	if s.IPv6 {
		strategy = "UseIP"
	}
	stream, _ := proxy["streamSettings"].(map[string]any)
	if stream == nil {
		stream = map[string]any{}
		proxy["streamSettings"] = stream
	}
	socket, _ := stream["sockopt"].(map[string]any)
	if socket == nil {
		socket = map[string]any{}
		stream["sockopt"] = socket
	}
	socket["domainStrategy"] = "Force" + strings.TrimPrefix(strategy, "Use")

	gateways := []string{"172.19.0.1/30"}
	routes := []string{"0.0.0.0/1", "128.0.0.0/1"}
	if s.IPv6 || s.StrictRoute && o.Platform == "linux" {
		gateways = append(gateways, "fd96:1::1/126")
		routes = append(routes, "::/1", "8000::/1")
	}
	routes = append(routes, o.DNSRoutes...)
	tun := map[string]any{
		"name": s.TunInterfaceName(), "mtu": s.MTU, "gateway": gateways, "autoSystemRoutingTable": routes,
		// The app registers one reusable socket controller for reconnects.
		"autoOutboundsInterface": "", "autoSystemDnsToGateway": o.SystemDNS,
	}
	if o.Platform == "windows" {
		tun["dns"] = []string{TunDNS}
		if s.StrictRoute {
			tun["autoSystemWfpBlockLeak"] = []string{"allexceptlan", "misconfigtun"}
		}
	}
	inbound := map[string]any{"tag": tunTag, "port": 0, "protocol": "tun", "settings": tun}
	if s.Sniff {
		inbound["sniffing"] = map[string]any{"enabled": true, "routeOnly": true, "destOverride": []string{"http", "tls", "quic"}}
	}

	userRules, directDomains, final, err := routePolicy(s)
	if err != nil {
		return nil, err
	}
	rules := []any{
		map[string]any{"type": "field", "inboundTag": []string{"dns-direct"}, "outboundTag": "direct"},
		map[string]any{"type": "field", "inboundTag": []string{"dns-proxy"}, "outboundTag": "proxy"},
		map[string]any{"type": "field", "inboundTag": []string{tunTag}, "network": "tcp,udp", "port": "53", "outboundTag": "dns"},
	}
	if !s.IPv6 && s.StrictRoute && o.Platform == "linux" {
		rules = append(rules, map[string]any{"type": "field", "ip": []string{"::/0"}, "outboundTag": "block"})
	}
	rules = append(rules, map[string]any{"type": "field", "ip": []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "::1/128", "fc00::/7", "fe80::/10", "ff00::/8"}, "outboundTag": "direct"})
	rules = append(rules, userRules...)
	rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{tunTag}, "outboundTag": final})

	primary, err := resolver(firstNonEmpty(s.DNS, "1.1.1.1"), "dns-proxy")
	if err != nil {
		return nil, err
	}
	bootstrap, err := resolver(firstNonEmpty(s.DNSFallback, "8.8.8.8"), "dns-direct")
	if err != nil {
		return nil, err
	}
	for _, host := range []string{p.Address, resolverHost(s.DNS)} {
		if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err != nil && host != "" {
			directDomains = append(directDomains, "full:"+host)
		}
	}
	servers := []any{primary}
	if len(directDomains) > 0 || final == "direct" {
		bootstrap["domains"] = directDomains
		bootstrap["skipFallback"] = true
		servers = append(servers, bootstrap)
	}
	if final == "direct" {
		primary["tag"] = "dns-direct"
	}
	dns := map[string]any{"servers": servers, "queryStrategy": strategy, "disableFallbackIfMatch": true}
	querySocks := map[string]any{"domainStrategy": "Force" + strings.TrimPrefix(strategy, "Use")}
	return json.MarshalIndent(map[string]any{
		"log": map[string]any{"loglevel": "info"}, "dns": dns,
		"inbounds": []any{inbound},
		"outbounds": []any{proxy,
			map[string]any{"tag": "direct", "protocol": "freedom", "streamSettings": map[string]any{"sockopt": querySocks}},
			map[string]any{"tag": "block", "protocol": "blackhole"},
			map[string]any{"tag": "dns", "protocol": "dns"},
		},
		"routing": map[string]any{"domainStrategy": "IPIfNonMatch", "rules": rules},
	}, "", "  ")
}

func resolver(raw, tag string) (map[string]any, error) {
	value := strings.TrimSpace(raw)
	if addr, err := netip.ParseAddr(strings.Trim(value, "[]")); err == nil {
		return map[string]any{"address": addr.String(), "tag": tag}, nil
	}
	u, err := url.Parse(value)
	if err == nil && u.Hostname() != "" && u.User == nil {
		switch u.Scheme {
		case "tcp", "https", "h2c":
			return map[string]any{"address": value, "tag": tag}, nil
		case "udp":
			if addr, err := netip.ParseAddr(u.Hostname()); err == nil {
				port := 53
				if u.Port() != "" {
					n, err := strconv.Atoi(u.Port())
					if err != nil || n < 1 || n > 65535 {
						break
					}
					port = n
				}
				return map[string]any{"address": addr.String(), "tag": tag, "port": port}, nil
			}
		}
	}
	return nil, fmt.Errorf("Xray ожидает IP, udp://IP, tcp:// или https:// для DNS")
}

func resolverHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func routePolicy(s model.AppSettings) ([]any, []string, string, error) {
	nodes, final := s.Graph.Nodes, s.Graph.Final
	if s.RoutingMode != model.RoutingPro {
		nodes, final = nil, s.SimpleFinal
		for _, rule := range s.Rules {
			nodes = append(nodes, model.RouteNode{Type: rule.Type, Values: []string{rule.Value}, Action: firstNonEmpty(rule.Action, "proxy")})
		}
	}
	if final == "" {
		final = "proxy"
	}
	if !validAction(final) {
		return nil, nil, "", fmt.Errorf("неизвестное действие маршрута %q", final)
	}
	var rules []any
	var direct []string
	for _, node := range nodes {
		if node.Action == "" || node.Type == "note" {
			continue
		}
		if !validAction(node.Action) {
			return nil, nil, "", fmt.Errorf("неизвестное действие маршрута %q", node.Action)
		}
		field, values := routeMatch(node)
		if len(values) == 0 {
			continue
		}
		rule := map[string]any{"type": "field", "inboundTag": []string{tunTag}, "outboundTag": node.Action}
		if field == "port" || field == "network" {
			rule[field] = strings.Join(values, ",")
		} else {
			rule[field] = values
		}
		rules = append(rules, rule)
		if field == "domain" && node.Action == "direct" {
			direct = append(direct, values...)
		}
	}
	return rules, direct, final, nil
}

func validAction(action string) bool {
	return action == "proxy" || action == "direct" || action == "block"
}

func routeMatch(node model.RouteNode) (string, []string) {
	var field, prefix string
	switch node.Type {
	case "domain":
		field, prefix = "domain", "domain:"
	case "domain_full":
		field, prefix = "domain", "full:"
	case "domain_keyword":
		field, prefix = "domain", "keyword:"
	case "domain_regex":
		field, prefix = "domain", "regexp:"
	case "geosite":
		field, prefix = "domain", "geosite:"
	case "geoip":
		field, prefix = "ip", "geoip:"
	case "ip", "network", "protocol", "port", "process":
		field = node.Type
	case "process_path":
		field = "process"
	default:
		return "", nil
	}
	var values []string
	for _, value := range node.Values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		switch field {
		case "domain":
			if node.Type == "domain" {
				value = strings.TrimPrefix(strings.TrimPrefix(value, "*."), ".")
			}
			if node.Type == "geosite" {
				value = strings.TrimPrefix(strings.ToLower(value), prefix)
				if tag, _, _ := strings.Cut(value, "@"); tag == "ru" {
					// Older rules used RU as a GeoSite tag. The database supplies CATEGORY-RU.
					value = "category-ru" + value[len(tag):]
				}
			}
		case "port":
			value = strings.ReplaceAll(strings.ReplaceAll(value, " ", ""), ":", "-")
		case "network":
			if value != "tcp" && value != "udp" {
				continue
			}
		}
		values = append(values, prefix+strings.TrimPrefix(value, prefix))
	}
	return field, values
}
