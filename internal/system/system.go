package system

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"opengon/internal/cmdutil"
)

// SystemInfo summarizes the host environment for diagnostics & UI display.
type SystemInfo struct {
	OS      string            `json:"os"`
	Arch    string            `json:"arch"`
	NumCPU  int               `json:"numCpu"`
	Tools   map[string]string `json:"tools"`
}

// GetSystemInfo detects OS details and installed developer tools.
func GetSystemInfo() SystemInfo {
	tools := map[string]string{}
	checks := []struct {
		name string
		bin  string
		args []string
	}{
		{"PHP", "php", []string{"-v"}},
		{"Node.js", "node", []string{"-v"}},
		{"Git", "git", []string{"--version"}},
		{"Composer", "composer", []string{"--version"}},
		{"Python", "python3", []string{"--version"}},
	}

	for _, c := range checks {
		bin := c.bin
		if c.bin == "python3" && runtime.GOOS == "windows" {
			bin = "python"
		}
		if path, err := exec.LookPath(bin); err == nil && path != "" {
			cmd := exec.Command(path, c.args...)
			cmdutil.HideWindow(cmd)
			out, err := cmd.CombinedOutput()
			if err == nil {
				line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
				if len(line) > 40 {
					line = line[:40] + "..."
				}
				tools[c.name] = line
			} else {
				tools[c.name] = "installed"
			}
		} else {
			tools[c.name] = "not found"
		}
	}

	return SystemInfo{
		OS:     runtime.GOOS,
		Arch:   runtime.GOARCH,
		NumCPU: runtime.NumCPU(),
		Tools:  tools,
	}
}

// OpenBrowser opens a URL in the user's default browser.
func OpenBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

// OpenFolder opens a directory in the native file explorer.
func OpenFolder(dir string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", dir).Start()
	case "darwin":
		return exec.Command("open", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}

// OpenTerminal opens a native terminal window in the given working directory.
func OpenTerminal(dir string) error {
	switch runtime.GOOS {
	case "windows":
		// Try Windows Terminal first, fallback to PowerShell / cmd
		if _, err := exec.LookPath("wt.exe"); err == nil {
			return exec.Command("wt.exe", "-d", dir).Start()
		}
		return exec.Command("cmd", "/C", "start", "powershell", "-NoExit", "-Command", fmt.Sprintf("Set-Location '%s'", dir)).Start()
	case "darwin":
		return exec.Command("open", "-a", "Terminal", dir).Start()
	default:
		terminals := [][]string{
			{"x-terminal-emulator", "--working-directory", dir},
			{"gnome-terminal", "--working-directory=" + dir},
			{"konsole", "--workdir", dir},
			{"xfce4-terminal", "--working-directory=" + dir},
			{"kitty", "--directory", dir},
			{"alacritty", "--working-directory", dir},
		}
		for _, t := range terminals {
			if _, err := exec.LookPath(t[0]); err == nil {
				return exec.Command(t[0], t[1:]...).Start()
			}
		}
		return fmt.Errorf("no supported Linux terminal emulator found")
	}
}

// SetAutorun enables or disables launching OpenGon automatically when the user logs in.
func SetAutorun(enable bool) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}

	if runtime.GOOS == "windows" {
		key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
		var cmd *exec.Cmd
		if enable {
			cmd = exec.Command("reg", "add", key, "/v", "OpenGon", "/t", "REG_SZ", "/d", fmt.Sprintf(`"%s"`, exe), "/f")
		} else {
			cmd = exec.Command("reg", "delete", key, "/v", "OpenGon", "/f")
		}
		cmdutil.HideWindow(cmd)
		if out, err := cmd.CombinedOutput(); err != nil && enable {
			return "", fmt.Errorf("autorun registry update failed: %s (%w)", string(out), err)
		}
		if enable {
			return "OpenGon enabled to start automatically with Windows", nil
		}
		return "OpenGon removed from Windows startup", nil
	}

	home, _ := os.UserHomeDir()
	desktopPath := filepath.Join(home, ".config", "autostart", "opengon.desktop")
	if !enable {
		_ = os.Remove(desktopPath)
		return "OpenGon removed from Linux autostart", nil
	}
	_ = os.MkdirAll(filepath.Dir(desktopPath), 0o755)
	entry := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=OpenGon\nExec=%s\nX-GNOME-Autostart-enabled=true\n", exe)
	if err := os.WriteFile(desktopPath, []byte(entry), 0o644); err != nil {
		return "", err
	}
	return "OpenGon enabled to start automatically on Linux login", nil
}
