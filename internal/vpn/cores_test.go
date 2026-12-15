//go:build windows || linux

package vpn

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"
	"time"

	"TomorrowClient/internal/cores"
	"TomorrowClient/internal/model"
	"TomorrowClient/internal/xray"
)

func TestMain(m *testing.M) {
	if RunProbeWorker() {
		return
	}
	os.Exit(m.Run())
}

const (
	realityKey = "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0"
	wgPrivate  = "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU="
	wgPublic   = "Cr8hWlKvtDt7nrvf2qBc4t4mU10BZX5oD/v7/3r9gGU="
	testUUID   = "b831381d-6324-4d53-ad4f-8cda48b30811"
	// A VLESS Encryption client string from Xray's own `xray vlessenc`.
	vlessEnc = "mlkem768x25519plus.native.0rtt.dL9i9FGxjZ3SHxWIMR5Ygz-2uVkLppKoSq13f0CmSzc"
)

var testSettings = model.AppSettings{
	Core:        model.CoreAuto,
	DNS:         "https://1.1.1.1/dns-query",
	DNSFallback: "8.8.8.8",
	TunName:     "TomorrowTunTest",
	Stack:       "gvisor",
	Rules: []model.RoutingRule{
		{Type: "domain", Value: "ads.example", Action: "block"},
		{Type: "domain", Value: "corp.example", Action: "direct"},
		{Type: "ip", Value: "8.8.8.8", Action: "direct"},
		{Type: "ip", Value: "10.8.0.0/16", Action: "proxy"},
		{Type: "process", Value: "chrome.exe", Action: "proxy"},
	},
}

// profileCases covers every protocol and transport the client can import.
// Each is run on every core that claims to support it.
var profileCases = []struct {
	name   string
	mutate func(p *model.Profile)
}{
	{"vless+reality+vision", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Flow = model.ProtoVLESS, testUUID, "xtls-rprx-vision"
		p.Security, p.PublicKey, p.ShortID, p.Fingerprint = "reality", realityKey, "0123456789abcdef", "chrome"
	}},
	{"vless+ws+tls+ed", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Security = model.ProtoVLESS, testUUID, "tls"
		p.Network, p.Path, p.Host, p.ALPN = "ws", "/ws?ed=2048", "example.com", "http/1.1"
	}},
	{"vless+httpupgrade", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Security = model.ProtoVLESS, testUUID, "tls"
		p.Network, p.Path, p.Host = "httpupgrade", "/up", "example.com"
	}},
	{"vless+xhttp+reality", func(p *model.Profile) {
		p.Protocol, p.UUID = model.ProtoVLESS, testUUID
		p.Security, p.PublicKey, p.ShortID, p.Fingerprint = "reality", realityKey, "ab", "chrome"
		p.Network, p.Path, p.Mode = "xhttp", "/x", "stream-up"
	}},
	{"vless+xhttp+extra", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Security = model.ProtoVLESS, testUUID, "tls"
		p.Network, p.Path, p.Host, p.Mode = "xhttp", "/x", "example.com", "packet-up"
		p.Extra = `{"xPaddingBytes":"100-1000","noGRPCHeader":true,"xmux":{"maxConcurrency":"16-32","hKeepAlivePeriod":30}}`
	}},
	{"vless+xhttp+downloadSettings", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Security = model.ProtoVLESS, testUUID, "tls"
		p.Network, p.Path, p.Mode = "xhttp", "/x", "auto"
		p.Extra = `{"downloadSettings":{"address":"dl.example.com","port":443,"network":"xhttp","security":"tls","xhttpSettings":{"path":"/x"}}}`
	}},
	{"vless+encryption", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Encryption = model.ProtoVLESS, testUUID, vlessEnc
	}},
	{"vless+grpc+reality", func(p *model.Profile) {
		p.Protocol, p.UUID = model.ProtoVLESS, testUUID
		p.Security, p.PublicKey, p.ShortID = "reality", realityKey, ""
		p.Network, p.ServiceName = "grpc", "gun"
	}},
	{"vmess+ws", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Network, p.Path = model.ProtoVMess, testUUID, "ws", "/v"
	}},
	{"vmess+alterid", func(p *model.Profile) {
		p.Protocol, p.UUID, p.AlterID = model.ProtoVMess, testUUID, 64
	}},
	{"vmess+grpc+tls", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Security, p.Network, p.ServiceName = model.ProtoVMess, testUUID, "tls", "grpc", "gun"
	}},
	{"vmess+h2", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Security, p.Network, p.Path, p.Host = model.ProtoVMess, testUUID, "tls", "h2", "/h", "example.com"
	}},
	{"vmess+tcp+http-header", func(p *model.Profile) {
		p.Protocol, p.UUID, p.HeaderType, p.Path, p.Host = model.ProtoVMess, testUUID, "http", "/", "example.com"
	}},
	{"vmess+kcp", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Network, p.HeaderType, p.Seed = model.ProtoVMess, testUUID, "kcp", "none", "seed"
	}},
	{"trojan", func(p *model.Profile) {
		p.Protocol, p.Password, p.Security = model.ProtoTrojan, "secret", "tls"
	}},
	{"trojan+insecure", func(p *model.Profile) {
		p.Protocol, p.Password, p.Security, p.AllowInsecure = model.ProtoTrojan, "secret", "tls", true
	}},
	{"shadowsocks", func(p *model.Profile) {
		p.Protocol, p.Method, p.Password, p.Port = model.ProtoShadowsocks, "aes-256-gcm", "secret", 8388
	}},
	{"shadowsocks-2022", func(p *model.Profile) {
		p.Protocol, p.Method, p.Password = model.ProtoShadowsocks, "2022-blake3-aes-128-gcm", "Y8PxFOE7smXq9UUTkPWfrg=="
	}},
	{"shadowsocks+obfs", func(p *model.Profile) {
		p.Protocol, p.Method, p.Password = model.ProtoShadowsocks, "chacha20-ietf-poly1305", "secret"
		p.Plugin, p.PluginOpts = "obfs-local", "obfs=http;obfs-host=example.com"
	}},
	{"hysteria2", func(p *model.Profile) {
		p.Protocol, p.Password, p.SNI = model.ProtoHysteria2, "secret", "example.com"
		p.Obfs, p.ObfsPassword, p.UpMbps, p.DownMbps = "salamander", "obfs", 50, 200
	}},
	{"hysteria2+hopping", func(p *model.Profile) {
		p.Protocol, p.Password, p.Ports = model.ProtoHysteria2, "secret", "20000-30000"
	}},
	{"hysteria", func(p *model.Profile) {
		p.Protocol, p.Password, p.ALPN = model.ProtoHysteria, "secret", "h3"
	}},
	{"tuic", func(p *model.Profile) {
		p.Protocol, p.UUID, p.Password = model.ProtoTUIC, testUUID, "secret"
		p.Congestion, p.UDPRelayMode, p.ALPN = "bbr", "native", "h3"
	}},
	{"wireguard", func(p *model.Profile) {
		p.Protocol, p.Port = model.ProtoWireGuard, 51820
		p.PrivateKey, p.PublicKey = wgPrivate, wgPublic
		p.LocalAddress, p.Reserved, p.MTU = "172.16.0.2/32,fd01::2/128", "1,2,3", 1280
	}},
	{"anytls", func(p *model.Profile) {
		p.Protocol, p.Password = model.ProtoAnyTLS, "secret"
	}},
	{"socks", func(p *model.Profile) {
		p.Protocol, p.Port, p.Username, p.Password = model.ProtoSOCKS, 1080, "u", "p"
	}},
	{"http", func(p *model.Profile) {
		p.Protocol, p.Port, p.Username, p.Password, p.Security = model.ProtoHTTP, 8443, "u", "p", "tls"
	}},
}

func profileFor(mutate func(*model.Profile)) model.Profile {
	p := model.Profile{ID: "p", Name: "test", Address: "example.com", Port: 443}
	mutate(&p)
	return p
}

func TestXrayAcceptsGeneratedConfigs(t *testing.T) {
	for _, tc := range profileCases {
		p := profileFor(tc.mutate)
		if err := cores.Supports(model.CoreXray, p); err != nil {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			settings := model.DefaultSettings()
			for _, mode := range []string{model.RoutingSimple, model.RoutingPro} {
				settings.RoutingMode = mode
				settings.Graph = model.RouteGraph{Final: "block", Nodes: []model.RouteNode{{Type: "domain", Values: []string{"example.org"}, Action: "direct"}, {Type: "port", Values: []string{"80", "443-445"}, Action: "proxy"}}}
				data, err := xray.BuildTunnel(p, settings, xray.TunnelOptions{Platform: runtime.GOOS})
				if err != nil {
					t.Fatalf("build: %v", err)
				}
				instance, err := newXrayInstance(data)
				if err != nil {
					t.Fatalf("parse %s: %v", mode, err)
				}
				_ = instance.Close()
			}
		})
	}
}

// TestProbeRejectsDeadServer: a TCP handshake cannot tell a dead server apart
// on a machine where something accepts every connection, so every core's probe
// has to fail by not completing a request through it.
func TestProbeRejectsDeadServer(t *testing.T) {
	dead := model.Profile{
		ID: "dead", Name: "dead",
		Protocol: model.ProtoTrojan,
		Address:  "192.0.2.1", // TEST-NET-1
		Port:     443,
		Password: "nope",
		Security: "tls",
	}
	for _, c := range cores.All {
		t.Run(string(c), func(t *testing.T) {
			start := time.Now()
			d, err := ProbeLatency(dead, c, ProbeOptions{})
			elapsed := time.Since(start)
			if err == nil {
				t.Fatalf("probe reported a dead server as reachable in %v", d)
			}
			t.Logf("failed after %v: %v", elapsed.Round(time.Millisecond), err)
			if elapsed > probeTimeout+2*time.Second {
				t.Errorf("probe took %v, well past the %v timeout", elapsed, probeTimeout)
			}
		})
	}
}

// TestProbeThroughLocalServer pushes a real request through a local Xray VLESS server.
func TestProbeThroughLocalServer(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	saved := probeURL
	probeURL = target.URL + "/generate_204"
	defer func() { probeURL = saved }()

	port, err := freeLoopbackPort()
	if err != nil {
		t.Fatal(err)
	}
	const id = "fe012dec-0112-4000-8000-0123456789ab"
	server := fmt.Sprintf(`{
		"log": {"loglevel": "none"},
        "inbounds": [{"protocol":"vless", "listen":"127.0.0.1", "port":%d, "settings":{"decryption":"none","clients":[{"id":%q}]}}],
        "outbounds": [{"protocol":"freedom","settings":{"finalRules":[{"action":"allow","ip":["127.0.0.1/32"]}]}}]
	}`, port, id)
	instance, err := newXrayInstance([]byte(server))
	if err != nil {
		t.Fatalf("test server: %v", err)
	}
	if err := instance.Start(); err != nil {
		t.Fatalf("start test server: %v", err)
	}
	defer instance.Close()

	p := model.Profile{
		ID: "local", Name: "local", Protocol: model.ProtoVLESS,
		Address: "127.0.0.1", Port: port, UUID: id,
	}
	for _, c := range cores.All {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(string(c)+"/"+method, func(t *testing.T) {
				d, err := ProbeLatency(p, c, ProbeOptions{Method: method, Timeout: 5 * time.Second})
				if err != nil {
					t.Fatalf("%s through %s failed: %v", method, c, err)
				}
				t.Logf("%s carried the %s in %v", c, method, d.Round(time.Microsecond))
			})
		}
	}

	// TCP ping reaches the server's port itself.
	if d, err := PingTCP("127.0.0.1", port, 2*time.Second); err != nil {
		t.Errorf("TCP ping to the local server failed: %v", err)
	} else {
		t.Logf("TCP handshake in %v", d.Round(time.Microsecond))
	}
	if _, err := PingTCP("127.0.0.1", 1, time.Second); err == nil {
		t.Error("TCP ping reported a closed port as open")
	}
}
