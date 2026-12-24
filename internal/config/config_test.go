package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigEnsureSaveLoadAndBOM(t *testing.T) {
	tmp := t.TempDir()
	cfg := DefaultConfig()
	cfg.RootDir = tmp
	cfg.WWWDir = filepath.Join(tmp, "www")

	m := &Manager{
		cfg:      cfg,
		filePath: filepath.Join(tmp, "usr", "opengon.json"),
	}

	if err := m.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs failed: %v", err)
	}

	// Verify default index.php was created
	if _, err := os.Stat(filepath.Join(cfg.WWWDir, "index.php")); err != nil {
		t.Fatalf("expected starter index.php: %v", err)
	}

	cfg.HTTPPort = 80
	cfg.IsolatedMode = true
	if err := m.Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Prepend a UTF-8 BOM to verify BOM-safe loading
	raw, err := os.ReadFile(m.filePath)
	if err != nil {
		t.Fatal(err)
	}
	bom := append([]byte{0xEF, 0xBB, 0xBF}, raw...)
	if err := os.WriteFile(m.filePath, bom, 0o644); err != nil {
		t.Fatal(err)
	}

	m2 := &Manager{filePath: m.filePath}
	if err := m2.Load(); err != nil {
		t.Fatalf("Load with UTF-8 BOM failed: %v", err)
	}
	if m2.Get().HTTPPort != 80 || !m2.Get().IsolatedMode {
		t.Fatalf("unexpected loaded config: %+v", m2.Get())
	}
}
