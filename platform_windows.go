//go:build windows

package main

import (
	"context"
	_ "embed"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	win "golang.org/x/sys/windows"
)

func configurePlatformWindow(window *options.App) {
	setWindowsAppIdentity()
	window.OnDomReady = func(_ context.Context) {
		if err := syncWindowsWindowIcon(); err != nil {
			println("Window icon:", err.Error())
		}
	}
	window.Windows = &windows.Options{
		WebviewIsTransparent: false,
		WindowIsTranslucent:  false,
		// Lock the webview down: no browser zoom controls or pinch-zoom.
		IsZoomControlEnabled: false,
		ZoomFactor:           1.0,
		DisablePinchZoom:     true,
	}
}

func configureDiagnosticCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func tunnelPrivileges() bool { return win.GetCurrentProcessToken().IsElevated() }

func showDownloadFolder(path string) error {
	return exec.Command("explorer.exe", "/select,", path).Start()
}

// coreBinaries lists the runtime files used by diagnostics. Xray loads
// wintun.dll next to the executable to create the TUN adapter.
var coreBinaries = []struct {
	name       string
	versionArg string
}{
	{"wintun.dll", ""},
}

// RunNetDiag returns a compact network picture: the interface table plus the
// IPv4 routing table, which is where TUN problems normally show up.
func (a *App) RunNetDiag() (string, error) {
	var sb strings.Builder

	sb.WriteString("=== netsh interface ipv4 show interfaces ===\n")
	sb.WriteString(runHidden(8*time.Second, "netsh", "interface", "ipv4", "show", "interfaces"))
	sb.WriteString("\n=== route print -4 ===\n")
	sb.WriteString(runHidden(8*time.Second, "route", "print", "-4"))

	out := strings.TrimSpace(sb.String())
	if out == "" {
		return "", fmt.Errorf("не удалось получить сетевую информацию")
	}
	return out, nil
}

func updateAssetScore(name string) int {
	score := 0
	if (strings.HasSuffix(name, ".exe") || strings.HasSuffix(name, ".zip")) && !strings.Contains(name, "arm64") && !strings.Contains(name, "linux") && !strings.Contains(name, "darwin") && (strings.Contains(name, "windows") || strings.Contains(name, "amd64") || strings.HasSuffix(name, ".exe")) {
		score = 1
		if strings.Contains(name, "installer") {
			score = 2
		}
	}
	return score
}

//go:embed build/windows/icon.ico
var trayIcon []byte

func validProcessName(value string) bool {
	return strings.HasSuffix(strings.ToLower(value), ".exe") && !strings.ContainsAny(value, "/\\")
}

func validProcessPath(value string) bool {
	return filepath.IsAbs(value) && strings.HasSuffix(strings.ToLower(value), ".exe")
}
