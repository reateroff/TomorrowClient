package main

// ProcessInfo describes a running executable that can be used in routing rules.
type ProcessInfo struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Application bool   `json:"application"`
	Icon        string `json:"icon"` // "data:image/png;base64,..." or "" when unavailable
}
