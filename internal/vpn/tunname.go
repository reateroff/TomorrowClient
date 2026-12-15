//go:build windows || linux

package vpn

import (
	"sync/atomic"

	"TomorrowClient/internal/model"
)

// activeTunName is the TUN adapter name in use for the current connection.
// It defaults to the built-in name and is overwritten by the engine on Connect,
// keeping the sing-box config and this stats matcher in agreement.
var activeTunName tunName

// tunName is read by the stats loop and interface lookup while Connect may be
// replacing it.
type tunName struct{ v atomic.Value }

func (t *tunName) Load() string {
	if s, ok := t.v.Load().(string); ok {
		return s
	}
	return model.DefaultTunName
}

func (t *tunName) Store(s string) { t.v.Store(s) }
