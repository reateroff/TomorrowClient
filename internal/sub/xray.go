package sub

import (
	"encoding/json"
	"net"
	"strconv"
	"strings"

	"TomorrowClient/internal/link"
	"TomorrowClient/internal/model"
)

// JSON subscriptions carry either share links, individual outbounds, or a list
// of Xray client configs. Import only remote proxy settings, never a provider's
// inbounds, routing, logs, or local listeners.
func jsonProfiles(body string) []model.Profile {
	var value any
	if json.Unmarshal([]byte(body), &value) != nil {
		return nil
	}
	var profiles []model.Profile
	addJSONProfiles(value, "", 0, &profiles)
	return profiles
}

func addJSONProfiles(value any, name string, depth int, out *[]model.Profile) {
	if depth > 12 {
		return
	}
	switch value := value.(type) {
	case string:
		if profile, err := link.Parse(value); err == nil {
			*out = append(*out, profile)
		}
	case []any:
		for _, entry := range value {
			addJSONProfiles(entry, name, depth+1, out)
		}
	case map[string]any:
		entry := obj(value)
		if entry.str("protocol") != "" {
			*out = append(*out, xrayOutbound(entry, name)...)
			return
		}
		if profile, ok := singBoxOutbound(entry); ok {
			profile.Raw = rawJSON(value)
			*out = append(*out, profile)
			return
		}
		if profile, ok := clashProxy(entry); ok {
			profile.Raw = rawJSON(value)
			*out = append(*out, profile)
			return
		}
		name = firstNonEmpty(entry.str("remarks"), entry.str("name"), name)
		for _, key := range []string{"profiles", "configs", "config", "outbounds", "outbound", "endpoints", "proxies", "servers", "links", "items", "data", "url", "link"} {
			addJSONProfiles(value[key], name, depth+1, out)
		}
	}
}

func xrayOutbound(out obj, groupName string) []model.Profile {
	protocol := model.Protocol(out.str("protocol"))
	if protocol == "hysteria" {
		protocol = model.ProtoHysteria2
	}
	switch protocol {
	case model.ProtoVLESS, model.ProtoVMess, model.ProtoTrojan, model.ProtoShadowsocks, model.ProtoSOCKS, model.ProtoHTTP, model.ProtoHysteria2, model.ProtoWireGuard:
	default:
		return nil
	}
	settings, stream := out.obj("settings"), out.obj("streamSettings")
	servers := settings.objs("vnext")
	if len(servers) == 0 {
		servers = settings.objs("servers")
	}
	if len(servers) == 0 {
		servers = []obj{settings}
	}
	var profiles []model.Profile
	for _, server := range servers {
		users := server.objs("users")
		if len(users) == 0 {
			users = []obj{server}
		}
		for _, user := range users {
			p := model.Profile{
				Protocol: protocol, Address: server.str("address"), Port: server.int("port"),
				Name: firstNonEmpty(out.str("remarks"), groupName, out.str("tag")),
				UUID: user.str("id"), Flow: user.str("flow"), Encryption: user.str("encryption"),
				Username: user.str("user"), Password: firstNonEmpty(user.str("pass"), user.str("password"), server.str("password")),
				Method: firstNonEmpty(server.str("method"), user.str("security")),
			}
			parseXrayStream(&p, stream)
			if protocol == model.ProtoWireGuard {
				peers := settings.objs("peers")
				if len(peers) == 0 {
					continue
				}
				peer := peers[0]
				host, port, _ := net.SplitHostPort(peer.str("endpoint"))
				p.Address = host
				p.Port, _ = strconv.Atoi(port)
				p.PrivateKey, p.PublicKey, p.PreSharedKey = settings.str("secretKey"), peer.str("publicKey"), peer.str("preSharedKey")
				p.LocalAddress, p.Reserved, p.MTU = strings.Join(settings.strs("address"), ","), joinInts(settings.list("reserved")), settings.int("mtu")
			}
			if p.Address == "" || p.Port < 1 || p.Port > 65535 {
				continue
			}
			// Store a single server/user entry so editing one profile never edits another.
			copy := make(obj, len(out)+1)
			for k, v := range out {
				copy[k] = v
			}
			copy["remarks"] = p.Name
			if protocol != model.ProtoWireGuard {
				remote := make(obj, len(server)+len(user))
				for k, v := range server {
					if k != "users" {
						remote[k] = v
					}
				}
				for k, v := range user {
					if k != "users" {
						remote[k] = v
					}
				}
				copy["settings"] = remote
			}
			p.Raw = rawJSON(copy)
			profiles = append(profiles, p)
		}
	}
	return profiles
}

func parseXrayStream(p *model.Profile, stream obj) {
	p.Network, p.Security = stream.str("network"), firstNonEmpty(stream.str("security"), "none")
	tls, reality := stream.obj("tlsSettings"), stream.obj("realitySettings")
	p.SNI = firstNonEmpty(reality.str("serverName"), tls.str("serverName"))
	p.Fingerprint = firstNonEmpty(reality.str("fingerprint"), tls.str("fingerprint"))
	p.PublicKey, p.ShortID, p.SpiderX = firstNonEmpty(reality.str("password"), reality.str("publicKey")), reality.str("shortId"), reality.str("spiderX")
	p.ALPN, p.AllowInsecure = strings.Join(tls.strs("alpn"), ","), tls.bool("allowInsecure")
	switch p.Network {
	case "ws", "httpupgrade", "xhttp", "splithttp":
		transport := stream.obj(p.Network + "Settings")
		p.Path, p.Host, p.Mode = transport.str("path"), firstNonEmpty(transport.str("host"), transport.obj("headers").str("Host")), transport.str("mode")
		if extra := transport.obj("extra"); len(extra) > 0 {
			p.Extra = rawJSON(extra)
		}
	case "grpc":
		grpc := stream.obj("grpcSettings")
		p.ServiceName = grpc.str("serviceName")
		if grpc.bool("multiMode") {
			p.Mode = "multi"
		}
	case "hysteria":
		p.Password = firstNonEmpty(stream.obj("hysteriaSettings").str("auth"), p.Password)
		for _, mask := range stream.obj("finalmask").objs("udp") {
			if mask.str("type") == "salamander" {
				p.Obfs, p.ObfsPassword = "salamander", mask.obj("settings").str("password")
			}
		}
	case "kcp", "mkcp":
		kcp := stream.obj("kcpSettings")
		p.Seed, p.HeaderType = kcp.str("seed"), kcp.obj("header").str("type")
	case "tcp", "raw":
		tcp := stream.obj(p.Network + "Settings").obj("header")
		p.HeaderType = tcp.str("type")
		p.Path = firstOf(tcp.obj("request").strs("path"))
		p.Host = strings.Join(tcp.obj("request").obj("headers").strs("Host"), ",")
	}
}
