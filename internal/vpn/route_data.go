//go:build windows || linux

package vpn

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"TomorrowClient/internal/model"
	"github.com/xtls/xray-core/common/platform"
)

var routeDataDir string
var routeDataMu sync.Mutex

func SetRouteDataDir(dir string) {
	routeDataMu.Lock()
	defer routeDataMu.Unlock()
	routeDataDir = filepath.Join(dir, "xray-assets")
	_ = os.Setenv(platform.AssetLocation, routeDataDir)
}

func ensureRouteData(s model.AppSettings) error {
	needed := map[string]bool{}
	if s.RoutingMode == model.RoutingPro {
		for _, n := range s.Graph.Nodes {
			if n.Action != "" {
				needed[n.Type] = true
			}
		}
	} else {
		for _, rule := range s.Rules {
			needed[rule.Type] = true
		}
	}
	if !needed["geoip"] && !needed["geosite"] {
		return nil
	}
	routeDataMu.Lock()
	defer routeDataMu.Unlock()
	files := []struct{ kind, address string }{
		{"geoip", "https://github.com/v2fly/geoip/releases/latest/download/geoip.dat"},
		{"geosite", "https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat"},
	}
	for _, entry := range files {
		if !needed[entry.kind] {
			continue
		}
		file := entry.kind + ".dat"
		if info, err := os.Stat(platform.GetAssetLocation(file)); err == nil && info.Size() > 0 {
			continue
		}
		if routeDataDir == "" {
			return fmt.Errorf("не задан каталог базы маршрутизации Xray")
		}
		if err := downloadRouteData(entry.address, filepath.Join(routeDataDir, file)); err != nil {
			return fmt.Errorf("загрузка %s: %w", file, err)
		}
	}
	return nil
}

func downloadRouteData(address, destination string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(destination), ".xray-data-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	const limit = 64 << 20
	n, copyErr := io.Copy(file, io.LimitReader(resp.Body, limit+1))
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 || n > limit {
		return fmt.Errorf("некорректный размер базы")
	}
	return os.Rename(file.Name(), destination)
}
