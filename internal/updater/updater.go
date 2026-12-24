package updater

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	CurrentVersion = "1.0.0"
	DefaultRepo    = "bismarr71/opengon"
)

// ReleaseInfo summarizes the latest GitHub Release check result.
type ReleaseInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseUrl"`
	ReleaseNotes   string `json:"releaseNotes"`
}

// CheckLatest queries GitHub Releases API for a newer version of OpenGon.
func CheckLatest(repo string) ReleaseInfo {
	if strings.TrimSpace(repo) == "" {
		repo = DefaultRepo
	}
	res := ReleaseInfo{
		CurrentVersion: CurrentVersion,
		LatestVersion:  CurrentVersion,
		ReleaseURL:     fmt.Sprintf("https://github.com/%s/releases", repo),
	}

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest("GET", fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo), nil)
	if err != nil {
		return res
	}
	req.Header.Set("User-Agent", "OpenGon/"+CurrentVersion)

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return res
	}
	defer resp.Body.Close()

	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return res
	}

	latest := strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v")
	if latest == "" {
		return res
	}
	res.LatestVersion = latest
	if payload.HTMLURL != "" {
		res.ReleaseURL = payload.HTMLURL
	}
	res.ReleaseNotes = payload.Body
	res.HasUpdate = isNewer(latest, CurrentVersion)
	return res
}

// isNewer compares semver strings like "1.1.0" vs "1.0.0".
func isNewer(latest, current string) bool {
	lp := parseSemver(latest)
	cp := parseSemver(current)
	for i := 0; i < 3; i++ {
		if lp[i] > cp[i] {
			return true
		}
		if lp[i] < cp[i] {
			return false
		}
	}
	return false
}

func parseSemver(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx != -1 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var nums [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		fmt.Sscanf(parts[i], "%d", &nums[i])
	}
	return nums
}
