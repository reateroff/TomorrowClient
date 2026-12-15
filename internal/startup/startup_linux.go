package startup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func Set(enabled bool) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(config, "autostart")
	target := filepath.Join(dir, "TomorrowClient.desktop")
	if !enabled {
		err := os.Remove(target)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.ContainsAny(exe, "=\r\n") {
		return fmt.Errorf("путь к приложению содержит недопустимый для автозапуска символ")
	}
	escaper := strings.NewReplacer("\\", "\\\\\\\\", "\"", "\\\\\"", "$", "\\\\$", "\x60", "\\\\\x60", "%", "%%")
	entry := "[Desktop Entry]\nType=Application\nName=TomorrowClient\nTerminal=false\nExec=\"" + escaper.Replace(exe) + "\"\n"

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tomorrowclient-*.desktop")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.WriteString(entry)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}
