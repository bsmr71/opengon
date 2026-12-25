//go:build !windows && !linux

package tray

// Callbacks connects system tray menu items to the OpenGon app.
type Callbacks struct {
	OnShow     func()
	OnStartAll func()
	OnStopAll  func()
	OnQuit     func()
}

// Start is a no-op on non-Windows platforms (keeps Linux builds CGo-free).
func Start(cb Callbacks) {}

// Stop is a no-op on non-Windows platforms.
func Stop() {}
