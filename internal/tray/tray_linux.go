//go:build linux

package tray

import (
	_ "embed"

	"github.com/energye/systray"
)

//go:embed icon.png
var iconData []byte

// Callbacks connects system tray menu items to the OpenGon app.
type Callbacks struct {
	OnShow     func()
	OnStartAll func()
	OnStopAll  func()
	OnQuit     func()
}

// Start launches the Linux StatusNotifierItem (D-Bus) system tray icon in a background goroutine.
func Start(cb Callbacks) {
	go func() {
		systray.Run(func() {
			systray.SetIcon(iconData)
			systray.SetTitle("OpenGon")
			systray.SetTooltip("OpenGon — Free & Open-Source Dev Environment")

			systray.SetOnClick(func(menu systray.IMenu) {
				if cb.OnShow != nil {
					cb.OnShow()
				}
			})
			systray.SetOnDClick(func(menu systray.IMenu) {
				if cb.OnShow != nil {
					cb.OnShow()
				}
			})

			mShow := systray.AddMenuItem("Open OpenGon", "Show OpenGon window")
			systray.AddSeparator()
			mStart := systray.AddMenuItem("Start All", "Start web server and databases")
			mStop := systray.AddMenuItem("Stop All", "Stop all running services")
			systray.AddSeparator()
			mQuit := systray.AddMenuItem("Quit", "Stop services and exit OpenGon")

			mShow.Click(func() {
				if cb.OnShow != nil {
					cb.OnShow()
				}
			})
			mStart.Click(func() {
				if cb.OnStartAll != nil {
					cb.OnStartAll()
				}
			})
			mStop.Click(func() {
				if cb.OnStopAll != nil {
					cb.OnStopAll()
				}
			})
			mQuit.Click(func() {
				systray.Quit()
				if cb.OnQuit != nil {
					cb.OnQuit()
				}
			})
		}, func() {})
	}()
}

// Stop exits the system tray cleanly.
func Stop() {
	systray.Quit()
}
