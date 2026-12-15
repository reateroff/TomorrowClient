//go:build windows || linux

package vpn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"time"

	"TomorrowClient/internal/model"
	"TomorrowClient/internal/xray"
)

// probeURL is fetched through the server being measured when the caller names
// no URL (a var so tests can point it at a local target). A 204 endpoint keeps
// the response to headers only, so the timing reflects the round trip and not
// the size of a body. Plain HTTP on purpose: a TLS handshake to the probe target
// would add its own negotiation on top of the proxy's.
var probeURL = model.DefaultPingURL

// probeTimeout bounds one measurement end to end when the caller sets none.
const probeTimeout = 8 * time.Second

// ProbeOptions shape one check through the proxy.
type ProbeOptions struct {
	Method  string        // http.MethodGet (default) or http.MethodHead
	URL     string        // default probeURL
	Timeout time.Duration // default probeTimeout
}

func (o ProbeOptions) withDefaults() ProbeOptions {
	if o.Method == "" {
		o.Method = http.MethodGet
	}
	if o.URL == "" {
		o.URL = probeURL
	}
	if o.Timeout <= 0 {
		o.Timeout = probeTimeout
	}
	return o
}

// maxConcurrentProbes caps how many servers are measured at once. Each probe
// starts its own core instance, so testing a large subscription without a cap
// would try to stand up dozens of cores at the same time.
const maxConcurrentProbes = 6

var probeSlots = make(chan struct{}, maxConcurrentProbes)

// ProbeLatency measures how long a real request through the given server takes
// on core c.
//
// It stands up a private instance of that core exposing just this profile on a
// loopback port, sends one request through it and tears the instance down. That
// is slower than a TCP handshake but it is the only measurement that actually
// proves the server works: the request only completes if the transport, TLS and
// credentials are all good — as that particular core implements them.
func ProbeLatency(p model.Profile, c model.Core, o ProbeOptions) (time.Duration, error) {
	return probeTransport(p, c, o, timedRequest)
}

func probeTransport(p model.Profile, _ model.Core, o ProbeOptions, measure func(*http.Transport, ProbeOptions) (time.Duration, error)) (time.Duration, error) {
	o = o.withDefaults()
	probeSlots <- struct{}{}
	defer func() { <-probeSlots }()

	ctx, cancel := context.WithTimeout(context.Background(), o.Timeout+3*time.Second)
	defer cancel()
	proxy, stop, err := startProbeWorker(ctx, p)
	if err != nil {
		return 0, err
	}
	defer stop()

	return measure(&http.Transport{
		Proxy:               http.ProxyURL(proxy),
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: o.Timeout,
	}, o)
}

const probeWorkerArg = "--tomorrow-xray-probe"

type probeReady struct {
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Error    string `json:"error"`
}

// Xray's system dialer holds a process-wide DNS client and outbound manager.
// A probe in the GUI process would replace the running tunnel's DNS settings.
func startProbeWorker(ctx context.Context, p model.Profile) (*url.URL, func(), error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, exe, probeWorkerArg)
	configureProbeCommand(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = in.Close()
		return nil, nil, err
	}
	if err = cmd.Start(); err != nil {
		_ = in.Close()
		_ = out.Close()
		return nil, nil, err
	}
	stop := func() { _ = in.Close(); _ = cmd.Wait() }
	if err = json.NewEncoder(in).Encode(p); err != nil {
		stop()
		return nil, nil, fmt.Errorf("запуск проверки Xray: %w", err)
	}
	var ready probeReady
	if err = json.NewDecoder(out).Decode(&ready); err != nil {
		stop()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return nil, nil, fmt.Errorf("проверка Xray не запустилась: %w", err)
	}
	if ready.Error != "" {
		stop()
		return nil, nil, fmt.Errorf("проверка Xray: %s", ready.Error)
	}
	return &url.URL{Scheme: "socks5", Host: fmt.Sprintf("127.0.0.1:%d", ready.Port), User: url.UserPassword(ready.User, ready.Password)}, stop, nil
}

// RunProbeWorker handles the private child process before Wails starts.
func RunProbeWorker() bool {
	if len(os.Args) != 2 || os.Args[1] != probeWorkerArg {
		return false
	}
	if err := serveProbe(os.Stdin, os.Stdout); err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(probeReady{Error: err.Error()})
	}
	return true
}

func serveProbe(in io.Reader, out io.Writer) error {
	var p model.Profile
	if err := json.NewDecoder(io.LimitReader(in, 8<<20)).Decode(&p); err != nil {
		return fmt.Errorf("не удалось прочитать профиль")
	}
	port, err := freeLoopbackPort()
	if err != nil {
		return err
	}
	user, pass := randomToken(), randomToken()
	cfg, err := xray.Build(p, xray.Local{Port: port, Username: user, Password: pass, Interface: bindInterface(p), LogLevel: "none"})
	if err != nil {
		return err
	}
	core, err := startXray(cfg, nil)
	if err != nil {
		return err
	}
	defer core.stop()
	if err := json.NewEncoder(out).Encode(probeReady{Port: port, User: user, Password: pass}); err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, in)
	return nil
}

// timedRequest sends the check request over the given transport and times it
// from the first byte out to the response headers.
func timedRequest(tr *http.Transport, o ProbeOptions) (time.Duration, error) {
	client := &http.Client{
		Timeout:   o.Timeout,
		Transport: tr,
		// A redirect is still an answer from the far side.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, o.Method, o.URL, nil)
	if err != nil {
		return 0, err
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	elapsed := time.Since(start)
	_ = resp.Body.Close()

	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("probe returned HTTP %d", resp.StatusCode)
	}
	return elapsed, nil
}

// freeLoopbackPort asks the OS for an unused port. There is a small window
// between closing the listener and the core binding it, which is acceptable
// here: a clash only fails this one attempt.
func freeLoopbackPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port, nil
}
