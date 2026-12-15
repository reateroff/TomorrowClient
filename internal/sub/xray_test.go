package sub

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"TomorrowClient/internal/model"
)

const xrayGroup = `[
  {"remarks":"🇩🇪 Berlin","inbounds":[{"protocol":"socks","port":8888}],"outbounds":[
    {"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"berlin.example","port":443,"users":[{"id":"fe012dec-0112-4000-8000-0123456789ab","encryption":"none"}]}]},"streamSettings":{"network":"xhttp","security":"reality","realitySettings":{"serverName":"cdn.example","password":"sample","shortId":"ab"},"xhttpSettings":{"mode":"stream-up","path":"/edge","extra":{"xPaddingBytes":"100-200"}}}},
    {"tag":"direct","protocol":"freedom"}]},
  {"remarks":"🇫🇮 Helsinki","outbounds":[
    {"tag":"edge","protocol":"shadowsocks","settings":{"servers":[{"address":"helsinki.example","port":8388,"method":"aes-128-gcm","password":"test"}]}},
    {"protocol":"blackhole"}]}
]`

func TestFetchXrayJSONGroupsProfiles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, xrayGroup)
	}))
	defer srv.Close()
	profiles, meta, err := Fetch(srv.URL, "group", nil)
	if err != nil {
		t.Fatal(err)
	}
	if meta.SourceJSON != xrayGroup {
		t.Fatal("subscription lost content from the original JSON document")
	}
	if len(profiles) != 2 || profiles[0].ID == profiles[1].ID {
		t.Fatalf("profiles: %+v", profiles)
	}
	first, next := profiles[0], profiles[1]
	if first.SubID != "group" || next.SubID != "group" || first.Name != "🇩🇪 Berlin" || next.Name != "🇫🇮 Helsinki" {
		t.Fatalf("group: %+v", profiles)
	}
	if first.Protocol != model.ProtoVLESS || first.Network != "xhttp" || first.PublicKey != "sample" || first.Extra == "" || next.Protocol != model.ProtoShadowsocks {
		t.Fatalf("protocols: %+v", profiles)
	}
	if edited, err := ParseEntry(first.Raw); err != nil || edited.Address != first.Address || edited.UUID != first.UUID {
		t.Fatalf("editable entry: %+v %v", edited, err)
	}
}

func TestParseBase64JSON(t *testing.T) {
	encoded := base64.RawStdEncoding.EncodeToString([]byte("\ufeff\n" + xrayGroup))
	if profiles, source, err := parseWithSource(encoded); err != nil || len(profiles) != 2 || source != xrayGroup {
		t.Fatalf("base64 JSON: %d %v", len(profiles), err)
	}
}

func TestJSONSubscriptionWithLinksKeepsDocument(t *testing.T) {
	const source = `{"profiles":["vless://fe012dec-0112-4000-8000-0123456789ab@edge.example:443#Edge"],"metadata":{"name":"Example"}}`
	profiles, original, err := parseWithSource(source)
	if err != nil || len(profiles) != 1 || original != source {
		t.Fatalf("JSON link list: %d profiles, source preserved=%t, err=%v", len(profiles), original == source, err)
	}
	if profiles[0].Name != "Edge" {
		t.Fatal("link name was lost")
	}
}

func TestSubscriptionRedirectDoesNotLeakDeviceHeaders(t *testing.T) {
	var hwid, referrer string
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hwid, referrer = r.Header.Get("x-hwid"), r.Referer()
		fmt.Fprint(w, xrayGroup)
	}))
	defer dest.Close()
	start := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL, http.StatusFound)
	}))
	defer start.Close()
	if _, _, err := Fetch(start.URL+"/secret", "group", map[string]string{"x-hwid": "device-secret"}); err != nil {
		t.Fatal(err)
	}
	if hwid != "" || referrer != "" {
		t.Fatal("device header or subscription URL reached another origin")
	}
}
