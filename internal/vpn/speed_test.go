//go:build windows || linux

package vpn

import (
	"TomorrowClient/internal/cores"
	"TomorrowClient/internal/model"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDownloadSpeedThroughXray(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write(make([]byte, 256<<10))
	}))
	defer target.Close()
	port, err := freeLoopbackPort()
	if err != nil {
		t.Fatal(err)
	}
	const id = "fe012dec-0112-4000-8000-0123456789ab"
	server := fmt.Sprintf(`{"log":{"loglevel":"none"},"inbounds":[{"protocol":"vless","listen":"127.0.0.1","port":%d,"settings":{"decryption":"none","clients":[{"id":%q}]}}],"outbounds":[{"protocol":"freedom","settings":{"finalRules":[{"action":"allow","ip":["127.0.0.1/32"]}]}}]}`, port, id)
	instance, err := newXrayInstance([]byte(server))
	if err != nil {
		t.Fatal(err)
	}
	if err = instance.Start(); err != nil {
		_ = instance.Close()
		t.Fatal(err)
	}
	defer instance.Close()
	p := model.Profile{Protocol: model.ProtoVLESS, Address: "127.0.0.1", Port: port, UUID: id}
	for _, c := range cores.All {
		t.Run(string(c), func(t *testing.T) {
			result, err := downloadSpeed(p, c, target.URL, 3*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if result.Bytes != 256<<10 || result.DownloadMbps <= 0 || result.Core != c {
				t.Fatalf("bad result %+v", result)
			}
			if _, err = downloadSpeed(p, c, target.URL+"/fail", 3*time.Second); err == nil {
				t.Fatal("accepted failed HTTP response")
			}
		})
	}
}
