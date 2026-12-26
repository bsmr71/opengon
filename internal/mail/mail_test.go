package mail

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncryptedSaveAndReload(t *testing.T) {
	tmp := t.TempDir()
	mgr := NewManager(tmp)

	saved, err := mgr.Save(Config{
		Enabled:    true,
		Preset:     "gmail",
		Host:       "smtp.gmail.com",
		Port:       587,
		Encryption: "tls",
		Username:   "dev@gmail.com",
		Password:   "super-secret-app-pass",
		FromEmail:  "dev@gmail.com",
		FromName:   "OpenGon",
	})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !saved.HasPassword || saved.Password != "" {
		t.Fatalf("expected sanitized config with HasPassword=true, got %+v", saved)
	}

	// Ensure plain-text password is NOT present on disk
	raw, err := os.ReadFile(filepath.Join(tmp, "usr", "mail-sender.json"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), "super-secret-app-pass") {
		t.Fatal("password was stored in plain text on disk!")
	}

	// Reload in a fresh manager and verify decryption works
	mgr2 := NewManager(tmp)
	full := mgr2.GetWithPassword()
	if full.Password != "super-secret-app-pass" || full.Host != "smtp.gmail.com" {
		t.Fatalf("decrypted reload mismatch: %+v", full)
	}

	// Saving again with empty Password must preserve existing password
	_, err = mgr2.Save(Config{
		Enabled:    true,
		Preset:     "gmail",
		Host:       "smtp.gmail.com",
		Port:       587,
		Encryption: "tls",
		Username:   "dev@gmail.com",
		Password:   "",
		FromEmail:  "dev@gmail.com",
	})
	if err != nil {
		t.Fatalf("Save preserve password: %v", err)
	}
	if mgr2.GetWithPassword().Password != "super-secret-app-pass" {
		t.Fatal("expected existing password to be preserved when saving blank password")
	}
}

func TestApplyToPHPIni(t *testing.T) {
	tmp := t.TempDir()
	ini := filepath.Join(tmp, "php.ini")
	_ = os.WriteFile(ini, []byte("[mail function]\nSMTP = localhost\nsmtp_port = 25\n;sendmail_path =\n"), 0o644)

	if err := ApplyToPHPIni(ini, true, `C:\opengon\opengon-cli.exe`); err != nil {
		t.Fatalf("ApplyToPHPIni enable: %v", err)
	}
	b, _ := os.ReadFile(ini)
	if !strings.Contains(string(b), `sendmail_path = "C:\opengon\opengon-cli.exe" sendmail`) {
		t.Fatalf("expected sendmail_path set, got:\n%s", string(b))
	}

	if err := ApplyToPHPIni(ini, false, ""); err != nil {
		t.Fatalf("ApplyToPHPIni disable: %v", err)
	}
	b, _ = os.ReadFile(ini)
	if !strings.Contains(string(b), "SMTP = 127.0.0.1") || !strings.Contains(string(b), "smtp_port = 1025") {
		t.Fatalf("expected Mailpit SMTP restored, got:\n%s", string(b))
	}
}
