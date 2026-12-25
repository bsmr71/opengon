package vhost

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BackupSite creates a compressed .zip snapshot of a project inside <RootDir>/backups/,
// automatically skipping heavy transient directories (node_modules, .git).
func (m *Manager) BackupSite(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", fmt.Errorf("invalid site name: %q", name)
	}
	cfg := m.cfgMgr.Get()
	srcDir := filepath.Join(cfg.WWWDir, name)
	st, err := os.Stat(srcDir)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("site directory not found: %s", srcDir)
	}

	backupDir := filepath.Join(cfg.RootDir, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}

	stamp := time.Now().Format("20060102-150405")
	outPath := filepath.Join(backupDir, fmt.Sprintf("%s-%s.zip", name, stamp))

	zf, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	defer zf.Close()

	zw := zip.NewWriter(zf)
	defer zw.Close()

	skipDirs := map[string]bool{
		"node_modules": true,
		".git":         true,
		".next":        true,
		".nuxt":        true,
		"__pycache__":  true,
	}

	err = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil || rel == "." {
			return nil
		}
		if d.IsDir() {
			if skipDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return nil
		}
		hdr.Name = filepath.ToSlash(filepath.Join(name, rel))
		hdr.Method = zip.Deflate

		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		_, copyErr := io.Copy(w, f)
		f.Close()
		return copyErr
	})
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}
