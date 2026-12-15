// Package cores knows which proxy engines the app carries, what each of them
// can run, and which one to use for a profile when the user leaves the choice
// to the app.
package cores

import (
	"encoding/json"
	"fmt"
	"strings"

	"TomorrowClient/internal/model"

	xraycore "github.com/xtls/xray-core/core"
)

// Info describes one core for the UI.
type Info struct {
	ID          model.Core `json:"id"`
	Name        string     `json:"name"`
	Version     string     `json:"version"`
	Description string     `json:"description"`
}

// All is every concrete core, in the order the UI lists them.
var All = []model.Core{model.CoreXray}

// List returns the only linked proxy core and the version compiled into the app.
func List() []Info {
	return []Info{{model.CoreXray, "Xray", xraycore.Version(), "Прокси, DNS и нативный TUN в одном ядре."}}
}

func Name(c model.Core) string {
	if c == model.CoreXray {
		return "Xray"
	}
	return string(c)
}

// Resolve accepts the legacy settings field so existing data still loads.
func Resolve(_ model.Core, p model.Profile) (model.Core, error) {
	return model.CoreXray, Supports(model.CoreXray, p)
}

func Supports(c model.Core, p model.Profile) error {
	if c != model.CoreXray {
		return fmt.Errorf("ядро %s больше не поддерживается", c)
	}
	if p.Address == "" || p.Port < 0 || p.Port > 65535 || p.Port == 0 && p.Protocol != model.ProtoWireGuard {
		return fmt.Errorf("в профиле нет корректного адреса сервера")
	}
	return xraySupports(p)
}

func xraySupports(p model.Profile) error {
	name := Name(model.CoreXray)
	switch p.Protocol {
	case model.ProtoVLESS, model.ProtoVMess, model.ProtoTrojan, model.ProtoShadowsocks,
		model.ProtoHysteria2, model.ProtoWireGuard, model.ProtoSOCKS, model.ProtoHTTP:
	default:
		return unsupported(name, "протокол "+string(p.Protocol))
	}
	switch n := network(p); n {
	case "tcp", "ws", "grpc", "httpupgrade", "xhttp", "kcp":
	case "http", "quic":
		return unsupported(name, "транспорт "+n+" (удалён из Xray)")
	default:
		if !udpProtocol(p) {
			return unsupported(name, "транспорт "+n)
		}
	}
	if p.AllowInsecure {
		return unsupported(name, "allowInsecure (удалён из Xray)")
	}
	if p.Protocol == model.ProtoVMess && p.AlterID > 0 {
		return unsupported(name, "VMess с alterId (только AEAD)")
	}
	if p.Plugin != "" {
		return unsupported(name, "плагины Shadowsocks")
	}
	if p.Ports != "" {
		return unsupported(name, "смена портов Hysteria2")
	}
	return nil
}

func unsupported(core, what string) error {
	return fmt.Errorf("%s не поддерживает %s", core, what)
}

// network normalizes the transport name across the spellings share links use.
// QUIC-native protocols carry no transport of their own.
func network(p model.Profile) string {
	if udpProtocol(p) {
		return "udp"
	}
	switch n := strings.ToLower(p.Network); n {
	case "", "tcp", "raw", "none":
		return "tcp"
	case "websocket":
		return "ws"
	case "h2":
		return "http"
	case "splithttp":
		return "xhttp"
	case "mkcp":
		return "kcp"
	default:
		return n
	}
}

// Network is network exported for the config generators, so every core reads a
// profile's transport the same way.
func Network(p model.Profile) string { return network(p) }

// udpProtocol reports protocols that bring their own transport.
func udpProtocol(p model.Profile) bool {
	switch p.Protocol {
	case model.ProtoHysteria, model.ProtoHysteria2, model.ProtoTUIC, model.ProtoWireGuard:
		return true
	}
	return false
}

func hasEncryption(p model.Profile) bool {
	return p.Protocol == model.ProtoVLESS && p.Encryption != "" && p.Encryption != "none"
}

// HasEncryption reports whether a profile uses VLESS Encryption.
func HasEncryption(p model.Profile) bool { return hasEncryption(p) }

// Extra decodes a profile's XHTTP "extra" object, nil when absent or invalid.
func Extra(p model.Profile) map[string]any {
	if p.Extra == "" {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(p.Extra), &m) != nil {
		return nil
	}
	return m
}

func extraHas(p model.Profile, key string) bool {
	_, ok := Extra(p)[key]
	return ok
}
