package vhost

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"opengon/internal/config"
)

func TestBackupSiteSkipsNodeModulesAndGit(t *testing.T) {
	tmp := t.TempDir()
	cfgMgr, err := config.NewManagerWithRoot(tmp)
	if err != nil {
		t.Fatalf("NewManagerWithRoot: %v", err)
	}
	siteDir := filepath.Join(cfgMgr.Get().WWWDir, "demo-app")
	_ = os.MkdirAll(filepath.Join(siteDir, "node_modules", "pkg"), 0o755)
	_ = os.MkdirAll(filepath.Join(siteDir, ".git"), 0o755)
	_ = os.WriteFile(filepath.Join(siteDir, "index.php"), []byte("<?php echo 'ok';"), 0o644)
	_ = os.WriteFile(filepath.Join(siteDir, "node_modules", "pkg", "a.js"), []byte("skip"), 0o644)
	_ = os.WriteFile(filepath.Join(siteDir, ".git", "HEAD"), []byte("skip"), 0o644)

	mgr := NewManager(cfgMgr)
	zipPath, err := mgr.BackupSite("demo-app")
	if err != nil {
		t.Fatalf("BackupSite: %v", err)
	}

	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer r.Close()

	if len(r.File) != 1 || r.File[0].Name != "demo-app/index.php" {
		t.Fatalf("unexpected zip entries: %+v", r.File)
	}
}
