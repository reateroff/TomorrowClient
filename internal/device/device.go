package device

// Info is what the client reports about the device.
type Info struct {
	HWID      string `json:"hwid"`
	OS        string `json:"os"`
	OSVersion string `json:"osVersion"`
	Model     string `json:"model"`
	UserAgent string `json:"userAgent"`
}
