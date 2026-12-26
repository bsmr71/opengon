package updater

import "testing"

func TestIsNewerSemverPrerelease(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"1.0.0-beta.9", "1.0.0-beta.10", false},
		{"1.0.0-beta.10", "1.0.0-beta.9", true},
		{"1.0.0-beta.10", "1.0.0-beta.10", false},
		{"1.0.0-beta.11", "1.0.0-beta.10", true},
		{"1.0.0-rc.1", "1.0.0-beta.10", true},
		{"1.0.0", "1.0.0-beta.10", true},
		{"1.0.0-beta.10", "1.0.0", false},
		{"1.0.1-beta.1", "1.0.0", true},
		{"v1.0.0-beta.9", "v1.0.0-beta.10", false},
	}

	for _, tc := range cases {
		got := isNewer(tc.latest, tc.current)
		if got != tc.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}
