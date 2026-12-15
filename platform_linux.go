package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"TomorrowClient/internal/vpn"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed build/appicon.png
var linuxWindowIcon []byte

//go:embed frontend/src/assets/logo-mark.png
var trayIcon []byte

func configurePlatformWindow(window *options.App) {
	window.Linux = &linux.Options{
		Icon: linuxWindowIcon, ProgramName: "TomorrowClient", WebviewGpuPolicy: linux.WebviewGpuPolicyNever,
	}
}

func configureDiagnosticCommand(*exec.Cmd) {}

func tunnelPrivileges() bool { return vpn.HasTunnelPrivileges() }

func showDownloadFolder(path string) error {
	return exec.Command("xdg-open", filepath.Dir(path)).Start()
}

var coreBinaries = []struct {
	name       string
	versionArg string
}{
	{"/dev/net/tun", ""},
}

func (a *App) RunNetDiag() (string, error) {
	links := runHidden(4*time.Second, "ip", "-brief", "link")
	routes := runHidden(4*time.Second, "ip", "route", "show")
	if links == "" && routes == "" {
		return "", fmt.Errorf("не удалось получить сетевую информацию")
	}
	return "=== ip -brief link ===\n" + links + "\n\n=== ip route show ===\n" + routes, nil
}

func updateAssetScore(name string) int {
	if strings.HasSuffix(name, "-linux-"+runtime.GOARCH+".tar.gz") {
		return 1
	}
	return 0
}

func validProcessName(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.Contains(value, "/")
}

func validProcessPath(value string) bool {
	return filepath.IsAbs(value) && filepath.Base(filepath.Clean(value)) != "/"
}

func (a *App) ListProcesses() []ProcessInfo {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	paths := map[string]ProcessInfo{}
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil || !entry.IsDir() {
			continue
		}
		path, err := os.Readlink(filepath.Join("/proc", entry.Name(), "exe"))
		if err != nil || !validProcessPath(path) || strings.HasSuffix(path, " (deleted)") {
			continue
		}
		paths[path] = ProcessInfo{Name: filepath.Base(path), Path: path, Application: true}
	}
	list := make([]ProcessInfo, 0, len(paths))
	for _, p := range paths {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Name == list[j].Name {
			return list[i].Path < list[j].Path
		}
		return list[i].Name < list[j].Name
	})
	return list
}
