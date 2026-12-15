package device

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

func Detect(userAgent string) Info {
	var uts unix.Utsname
	version := ""
	if unix.Uname(&uts) == nil {
		version = unix.ByteSliceToString(uts.Release[:])
	}
	model := readValue("/sys/class/dmi/id/product_name")
	if model == "" {
		model = "PC"
	}
	return Info{
		HWID: machineHWID(), OS: "Linux", OSVersion: version, Model: model, UserAgent: userAgent,
	}
}

func readValue(path string) string {
	value, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(value))
}

func machineHWID() string {
	id := readValue("/etc/machine-id")
	if decoded, err := hex.DecodeString(id); err != nil || len(decoded) != 16 {
		return ""
	}
	hash := sha256.Sum256([]byte("TomorrowClient:" + strings.ToLower(id)))
	return hex.EncodeToString(hash[:16])
}

// The Windows-specific INCY algorithm uses MachineGuid. Linux keeps the
// native stable ID instead.
func IncyHWID() string { return machineHWID() }
