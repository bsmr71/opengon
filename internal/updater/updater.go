package updater

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"opengon/internal/cmdutil"
)

const (
	CurrentVersion = "1.0.0-beta.10"
	DefaultRepo    = "bsmr71/opengon"
)

// ReleaseInfo summarizes the latest GitHub Release check result.
type ReleaseInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	IsPrerelease   bool   `json:"isPrerelease"`
	ReleaseURL     string `json:"releaseUrl"`
	ReleaseNotes   string `json:"releaseNotes"`
	AssetName      string `json:"assetName"`
	AssetURL       string `json:"assetUrl"`
	PlatformLabel  string `json:"platformLabel"`
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghRelease struct {
	TagName    string    `json:"tag_name"`
	HTMLURL    string    `json:"html_url"`
	Body       string    `json:"body"`
	Prerelease bool      `json:"prerelease"`
	Draft      bool      `json:"draft"`
	Assets     []ghAsset `json:"assets"`
}

// CheckLatest queries GitHub Releases API for a newer version of OpenGon (including pre-releases when running a beta build).
func CheckLatest(repo string) ReleaseInfo {
	if strings.TrimSpace(repo) == "" {
		repo = DefaultRepo
	}
	res := ReleaseInfo{
		CurrentVersion: CurrentVersion,
		LatestVersion:  CurrentVersion,
		ReleaseURL:     fmt.Sprintf("https://github.com/%s/releases", repo),
		PlatformLabel:  detectPlatformLabel(),
	}

	client := &http.Client{Timeout: 8 * time.Second}
	includePre := strings.Contains(CurrentVersion, "-")

	var chosen *ghRelease
	if !includePre {
		if rel, err := fetchSingleRelease(client, fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)); err == nil && rel != nil {
			chosen = rel
		}
	}
	if chosen == nil {
		if rels, err := fetchReleaseList(client, fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=10", repo)); err == nil {
			for i := range rels {
				if rels[i].Draft {
					continue
				}
				if !includePre && rels[i].Prerelease {
					continue
				}
				chosen = &rels[i]
				break
			}
			// Fallback to newest non-draft release if no stable release exists yet
			if chosen == nil {
				for i := range rels {
					if !rels[i].Draft {
						chosen = &rels[i]
						break
					}
				}
			}
		}
	}

	if chosen == nil {
		return res
	}

	latest := strings.TrimPrefix(strings.TrimSpace(chosen.TagName), "v")
	if latest == "" {
		return res
	}
	res.LatestVersion = latest
	res.IsPrerelease = chosen.Prerelease
	if chosen.HTMLURL != "" {
		res.ReleaseURL = chosen.HTMLURL
	}
	res.ReleaseNotes = chosen.Body
	res.HasUpdate = isNewer(latest, CurrentVersion)
	res.AssetName, res.AssetURL = selectAssetForOS(chosen.Assets)
	return res
}

// DownloadAndInstall downloads the appropriate installer/package for the current OS and launches it.
func DownloadAndInstall(assetURL, assetName string) (string, error) {
	if strings.TrimSpace(assetURL) == "" {
		return "", fmt.Errorf("no matching release package URL found for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if assetName == "" {
		assetName = filepath.Base(assetURL)
	}

	tmpDir := filepath.Join(os.TempDir(), "opengon-update")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return "", err
	}
	destPath := filepath.Join(tmpDir, assetName)

	client := &http.Client{Timeout: 10 * time.Minute}
	req, err := http.NewRequest("GET", assetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "OpenGon/"+CurrentVersion)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return "", err
	}
	f.Close()

	if runtime.GOOS == "windows" {
		if strings.HasSuffix(strings.ToLower(destPath), ".exe") {
			// Full silent auto-update: wait for current OpenGon to exit, run NSIS silently (/S /D=<dir>), then relaunch OpenGon!
			exePath, _ := os.Executable()
			installDir := filepath.Dir(exePath)
			if installDir == "" || installDir == "." {
				installDir = `C:\opengon`
			}
			relaunchExe := filepath.Join(installDir, "OpenGon.exe")
			if exePath != "" {
				relaunchExe = exePath
			}
			scriptPath := filepath.Join(tmpDir, "apply-update.ps1")
			script := fmt.Sprintf(`$ErrorActionPreference = 'SilentlyContinue'
for ($i = 0; $i -lt 30; $i++) {
  if (-not (Get-Process -Id %d -ErrorAction SilentlyContinue)) { break }
  Start-Sleep -Milliseconds 300
}
Start-Sleep -Milliseconds 400
$p = Start-Process -FilePath '%s' -ArgumentList '/S', '/D=%s' -Wait -PassThru
Start-Sleep -Milliseconds 500
if (Test-Path '%s') {
  Start-Process -FilePath '%s'
} elseif (Test-Path 'C:\opengon\OpenGon.exe') {
  Start-Process -FilePath 'C:\opengon\OpenGon.exe'
}
`, os.Getpid(), strings.ReplaceAll(destPath, "'", "''"), strings.ReplaceAll(installDir, "'", "''"), strings.ReplaceAll(relaunchExe, "'", "''"), strings.ReplaceAll(relaunchExe, "'", "''"))
			if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
				return destPath, err
			}
			ps := fmt.Sprintf("Start-Process -FilePath 'powershell.exe' -ArgumentList '-NoProfile','-ExecutionPolicy','Bypass','-WindowStyle','Hidden','-File','%s' -Verb RunAs", strings.ReplaceAll(scriptPath, "'", "''"))
			cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
			cmdutil.HideWindow(cmd)
			if err := cmd.Start(); err != nil {
				return destPath, fmt.Errorf("downloaded to %s but failed to launch silent updater: %w", destPath, err)
			}
			return fmt.Sprintf("Updating silently (%s)... Accept UAC and OpenGon will relaunch automatically.", assetName), nil
		}
		return fmt.Sprintf("Downloaded update to %s", destPath), nil
	}

	// Linux auto-install according to package type
	lower := strings.ToLower(assetName)
	var cmdArgs []string
	switch {
	case strings.HasSuffix(lower, ".pkg.tar.zst") && hasCmd("pacman"):
		cmdArgs = []string{"pacman", "-U", "--noconfirm", destPath}
	case strings.HasSuffix(lower, ".deb") && hasCmd("apt-get"):
		cmdArgs = []string{"apt-get", "install", "-y", destPath}
	case strings.HasSuffix(lower, ".rpm") && hasCmd("dnf"):
		cmdArgs = []string{"dnf", "install", "-y", destPath}
	case strings.HasSuffix(lower, ".rpm") && hasCmd("zypper"):
		cmdArgs = []string{"zypper", "--non-interactive", "install", "--allow-unsigned-rpm", destPath}
	case strings.HasSuffix(lower, ".tar.gz"):
		cmdArgs = []string{"sh", "-c", fmt.Sprintf(
			"TMP=$(mktemp -d) && tar -xzf %q -C \"$TMP\" && install -Dm755 \"$TMP/opengon\" /usr/local/bin/opengon && install -Dm755 \"$TMP/opengon-cli\" /usr/local/bin/opengon-cli && rm -rf \"$TMP\"",
			destPath,
		)}
	default:
		return fmt.Sprintf("Downloaded update package to %s. Please install it with your package manager.", destPath), nil
	}

	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.Command(cmdArgs[0], cmdArgs[1:]...)
	} else if hasCmd("pkexec") {
		cmd = exec.Command("pkexec", cmdArgs...)
	} else {
		return destPath, fmt.Errorf("downloaded to %s — run in terminal: sudo %s", destPath, strings.Join(cmdArgs, " "))
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 220 {
			msg = msg[len(msg)-220:]
		}
		return destPath, fmt.Errorf("update install failed: %v (%s)", err, msg)
	}
	return fmt.Sprintf("Updated successfully using %s! Please restart OpenGon.", assetName), nil
}

func selectAssetForOS(assets []ghAsset) (string, string) {
	preferred := preferredAssetNames()
	for _, want := range preferred {
		for _, a := range assets {
			if strings.EqualFold(a.Name, want) {
				return a.Name, a.BrowserDownloadURL
			}
		}
	}
	return "", ""
}

func preferredAssetNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"opengon-amd64-installer.exe", "opengon.exe"}
	}
	if runtime.GOOS == "linux" {
		switch {
		case hasCmd("pacman"):
			return []string{"opengon-linux-amd64.pkg.tar.zst", "opengon-linux-amd64.tar.gz"}
		case hasCmd("apt-get") || hasCmd("dpkg"):
			return []string{"opengon-linux-amd64.deb", "opengon-linux-amd64.tar.gz"}
		case hasCmd("dnf") || hasCmd("zypper") || hasCmd("rpm"):
			return []string{"opengon-linux-amd64.rpm", "opengon-linux-amd64.tar.gz"}
		default:
			return []string{"opengon-linux-amd64.tar.gz"}
		}
	}
	return nil
}

func detectPlatformLabel() string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("Windows (%s) • NSIS Installer", runtime.GOARCH)
	}
	if runtime.GOOS == "linux" {
		switch {
		case hasCmd("pacman"):
			return fmt.Sprintf("Linux (%s) • Arch / pacman (.pkg.tar.zst)", runtime.GOARCH)
		case hasCmd("apt-get"):
			return fmt.Sprintf("Linux (%s) • Debian / Ubuntu (.deb)", runtime.GOARCH)
		case hasCmd("dnf"):
			return fmt.Sprintf("Linux (%s) • Fedora / RHEL (.rpm)", runtime.GOARCH)
		case hasCmd("zypper"):
			return fmt.Sprintf("Linux (%s) • openSUSE (.rpm)", runtime.GOARCH)
		default:
			return fmt.Sprintf("Linux (%s) • Universal (.tar.gz)", runtime.GOARCH)
		}
	}
	return fmt.Sprintf("%s (%s)", runtime.GOOS, runtime.GOARCH)
}

func hasCmd(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func fetchSingleRelease(client *http.Client, url string) (*ghRelease, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenGon/"+CurrentVersion)
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, fmt.Errorf("status %v", err)
	}
	defer resp.Body.Close()
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func fetchReleaseList(client *http.Client, url string) ([]ghRelease, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenGon/"+CurrentVersion)
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, fmt.Errorf("status %v", err)
	}
	defer resp.Body.Close()
	var rels []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rels); err != nil {
		return nil, err
	}
	return rels, nil
}

// isNewer compares semver strings including pre-releases (e.g. "1.0.0" > "1.0.0-beta.1", "1.0.0-beta.2" > "1.0.0-beta.1").
func isNewer(latest, current string) bool {
	lp, lpre := parseSemver(latest)
	cp, cpre := parseSemver(current)
	for i := 0; i < 3; i++ {
		if lp[i] > cp[i] {
			return true
		}
		if lp[i] < cp[i] {
			return false
		}
	}
	if lpre == cpre {
		return false
	}
	// Stable release (empty prerelease) is newer than any prerelease of the same version
	if lpre == "" {
		return true
	}
	if cpre == "" {
		return false
	}
	return comparePrerelease(lpre, cpre) > 0
}

// comparePrerelease compares two SemVer 2.0.0 prerelease identifiers numerically when segments are digits
// (e.g. "beta.10" > "beta.9", "rc.1" > "beta.10").
func comparePrerelease(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, erra := strconv.Atoi(pa[i])
		nb, errb := strconv.Atoi(pb[i])
		if erra == nil && errb == nil {
			if na > nb {
				return 1
			}
			return -1
		}
		if erra == nil {
			return -1
		}
		if errb == nil {
			return 1
		}
		if pa[i] > pb[i] {
			return 1
		}
		return -1
	}
	if len(pa) > len(pb) {
		return 1
	}
	if len(pa) < len(pb) {
		return -1
	}
	return 0
}

func parseSemver(v string) ([3]int, string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexByte(v, '+'); idx != -1 {
		v = v[:idx]
	}
	var pre string
	if idx := strings.IndexByte(v, '-'); idx != -1 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var nums [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		fmt.Sscanf(parts[i], "%d", &nums[i])
	}
	return nums, pre
}
