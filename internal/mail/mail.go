package mail

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Config holds the user's Mail Sender settings (Password is never written in plain-text to disk).
type Config struct {
	Enabled     bool   `json:"enabled"`
	Preset      string `json:"preset"`     // "gmail", "outlook", "brevo", "resend", "mailgun", "mailpit", "custom"
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"` // "tls" (STARTTLS 587), "ssl" (SMTPS 465), "none"
	Username    string `json:"username"`
	Password    string `json:"password"`    // plain in memory for UI; encrypted on disk
	HasPassword bool   `json:"hasPassword"` // true when a password is stored
	FromEmail   string `json:"fromEmail"`
	FromName    string `json:"fromName"`
}

type diskConfig struct {
	Enabled      bool   `json:"enabled"`
	Preset       string `json:"preset"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Encryption   string `json:"encryption"`
	Username     string `json:"username"`
	PasswordEnc  string `json:"passwordEnc,omitempty"`
	FromEmail    string `json:"fromEmail"`
	FromName     string `json:"fromName"`
}

// Manager persists encrypted SMTP credentials and sends emails.
type Manager struct {
	mu       sync.RWMutex
	filePath string
	cfg      Config
}

// NewManager initializes the mail manager storing encrypted config at <rootDir>/usr/mail-sender.json.
func NewManager(rootDir string) *Manager {
	m := &Manager{
		filePath: filepath.Join(rootDir, "usr", "mail-sender.json"),
		cfg: Config{
			Enabled:    false,
			Preset:     "gmail",
			Host:       "smtp.gmail.com",
			Port:       587,
			Encryption: "tls",
			FromName:   "OpenGon Local",
		},
	}
	_ = m.load()
	return m
}

// Get returns a sanitized copy of the config (Password is omitted; HasPassword indicates if saved).
func (m *Manager) Get() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := m.cfg
	out.HasPassword = out.Password != ""
	out.Password = ""
	return out
}

// GetWithPassword returns the full config including decrypted password (for internal SMTP sending & .env copy).
func (m *Manager) GetWithPassword() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := m.cfg
	out.HasPassword = out.Password != ""
	return out
}

// Save updates and encrypts the Mail Sender config to disk.
// If incoming Password is empty and a password was already saved, the existing password is preserved.
func (m *Manager) Save(next Config) (Config, error) {
	m.mu.Lock()
	if strings.TrimSpace(next.Password) == "" && m.cfg.Password != "" {
		next.Password = m.cfg.Password
	}
	if next.Port <= 0 {
		next.Port = 587
	}
	if strings.TrimSpace(next.Encryption) == "" {
		next.Encryption = "tls"
	}
	if strings.TrimSpace(next.FromName) == "" {
		next.FromName = "OpenGon Local"
	}
	m.cfg = next
	m.mu.Unlock()

	if err := m.saveToDisk(); err != nil {
		return m.Get(), err
	}
	return m.Get(), nil
}

// SendTestEmail sends a verification test email to the specified recipient using the current SMTP config.
func (m *Manager) SendTestEmail(to string) error {
	to = strings.TrimSpace(to)
	if to == "" {
		return errors.New("recipient email address is required")
	}
	cfg := m.GetWithPassword()
	from := strings.TrimSpace(cfg.FromEmail)
	if from == "" {
		from = strings.TrimSpace(cfg.Username)
	}
	if from == "" {
		from = "noreply@opengon.test"
	}

	subject := "OpenGon Mail Sender — Test Email"
	body := fmt.Sprintf(
		"Hello!\r\n\r\nThis is a test email sent from OpenGon Mail Sender.\r\nSMTP Host: %s:%d (%s)\r\nTime: %s\r\n",
		cfg.Host, cfg.Port, strings.ToUpper(cfg.Encryption), time.Now().Format(time.RFC1123),
	)
	raw := fmt.Sprintf(
		"From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		cfg.FromName, from, to, subject, time.Now().Format(time.RFC1123Z), body,
	)
	return m.SendRaw(from, []string{to}, []byte(raw))
}

// SendRawRFC822 parses To/Cc/Bcc/From headers from a raw RFC822 message (from PHP mail() stdin) and sends it via SMTP.
func (m *Manager) SendRawRFC822(raw []byte) error {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("parse RFC822 email: %w", err)
	}

	cfg := m.GetWithPassword()
	from := strings.TrimSpace(cfg.FromEmail)
	if hdrFrom := msg.Header.Get("From"); hdrFrom != "" {
		if addr, err := mail.ParseAddress(hdrFrom); err == nil && addr.Address != "" {
			from = addr.Address
		}
	}
	if from == "" {
		from = strings.TrimSpace(cfg.Username)
	}
	if from == "" {
		from = "noreply@opengon.test"
	}

	var recipients []string
	for _, hdr := range []string{"To", "Cc", "Bcc"} {
		if val := msg.Header.Get(hdr); val != "" {
			if list, err := mail.ParseAddressList(val); err == nil {
				for _, a := range list {
					if a.Address != "" {
						recipients = append(recipients, a.Address)
					}
				}
			}
		}
	}
	if len(recipients) == 0 {
		return errors.New("no recipients found in To/Cc/Bcc headers")
	}

	return m.SendRaw(from, recipients, raw)
}

// SendRaw connects to the configured SMTP server (STARTTLS, SSL/TLS, or Plain) and delivers the raw message.
func (m *Manager) SendRaw(from string, to []string, raw []byte) error {
	cfg := m.GetWithPassword()
	if strings.TrimSpace(cfg.Host) == "" {
		return errors.New("SMTP host is not configured")
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
	tlsCfg := &tls.Config{ServerName: cfg.Host}

	var c *smtp.Client
	var err error

	switch strings.ToLower(cfg.Encryption) {
	case "ssl", "smtps":
		conn, dialErr := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", addr, tlsCfg)
		if dialErr != nil {
			return fmt.Errorf("SMTP SSL connect failed (%s): %w", addr, dialErr)
		}
		c, err = smtp.NewClient(conn, cfg.Host)
		if err != nil {
			conn.Close()
			return err
		}
	default:
		conn, dialErr := net.DialTimeout("tcp", addr, 10*time.Second)
		if dialErr != nil {
			return fmt.Errorf("SMTP connect failed (%s): %w", addr, dialErr)
		}
		c, err = smtp.NewClient(conn, cfg.Host)
		if err != nil {
			conn.Close()
			return err
		}
		if strings.ToLower(cfg.Encryption) == "tls" {
			if ok, _ := c.Extension("STARTTLS"); ok {
				if err := c.StartTLS(tlsCfg); err != nil {
					c.Close()
					return fmt.Errorf("SMTP STARTTLS failed: %w", err)
				}
			}
		}
	}
	defer c.Close()

	if strings.TrimSpace(cfg.Username) != "" {
		auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("SMTP authentication failed (for Gmail, make sure you use a 16-char App Password): %w", err)
		}
	}

	if err := c.Mail(from); err != nil {
		return fmt.Errorf("MAIL FROM failed: %w", err)
	}
	for _, rcpt := range to {
		if err := c.Rcpt(rcpt); err != nil {
			return fmt.Errorf("RCPT TO %s failed: %w", rcpt, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// LaravelEnvSnippet returns a ready-to-paste Laravel .env MAIL_* block.
func (m *Manager) LaravelEnvSnippet() string {
	cfg := m.GetWithPassword()
	if !cfg.Enabled {
		return strings.Join([]string{
			"MAIL_MAILER=smtp",
			"MAIL_HOST=127.0.0.1",
			"MAIL_PORT=1025",
			"MAIL_USERNAME=null",
			"MAIL_PASSWORD=null",
			"MAIL_ENCRYPTION=null",
			"MAIL_FROM_ADDRESS=\"hello@opengon.test\"",
			"MAIL_FROM_NAME=\"${APP_NAME}\"",
		}, "\n")
	}
	enc := strings.ToLower(cfg.Encryption)
	if enc == "none" || enc == "" {
		enc = "null"
	}
	from := cfg.FromEmail
	if from == "" {
		from = cfg.Username
	}
	return strings.Join([]string{
		"MAIL_MAILER=smtp",
		fmt.Sprintf("MAIL_HOST=%s", cfg.Host),
		fmt.Sprintf("MAIL_PORT=%d", cfg.Port),
		fmt.Sprintf("MAIL_USERNAME=%s", cfg.Username),
		fmt.Sprintf("MAIL_PASSWORD=\"%s\"", cfg.Password),
		fmt.Sprintf("MAIL_ENCRYPTION=%s", enc),
		fmt.Sprintf("MAIL_FROM_ADDRESS=\"%s\"", from),
		fmt.Sprintf("MAIL_FROM_NAME=\"%s\"", cfg.FromName),
	}, "\n")
}

// ApplyToPHPIni updates php.ini [mail function] so PHP mail() uses either opengon-cli sendmail or Mailpit.
func ApplyToPHPIni(iniPath string, enabled bool, cliPath string) error {
	if strings.TrimSpace(iniPath) == "" {
		return nil
	}
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		return err
	}
	sep := "\n"
	if strings.Contains(string(raw), "\r\n") {
		sep = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")

	var sendmailVal string
	if enabled && cliPath != "" {
		sendmailVal = fmt.Sprintf(`"%s" sendmail`, cliPath)
	}

	foundSMTP, foundPort, foundSendmail := false, false, false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		low := strings.ToLower(trim)
		if strings.HasPrefix(low, "smtp =") || strings.HasPrefix(low, "smtp=") || strings.HasPrefix(low, ";smtp =") {
			if !enabled {
				lines[i] = "SMTP = 127.0.0.1"
			}
			foundSMTP = true
		} else if strings.HasPrefix(low, "smtp_port") || strings.HasPrefix(low, ";smtp_port") {
			if !enabled {
				lines[i] = "smtp_port = 1025"
			}
			foundPort = true
		} else if strings.HasPrefix(low, "sendmail_path") || strings.HasPrefix(low, ";sendmail_path") {
			if enabled && sendmailVal != "" {
				lines[i] = "sendmail_path = " + sendmailVal
			} else {
				lines[i] = ";sendmail_path ="
			}
			foundSendmail = true
		}
	}

	if !enabled {
		if !foundSMTP {
			lines = append(lines, "SMTP = 127.0.0.1")
		}
		if !foundPort {
			lines = append(lines, "smtp_port = 1025")
		}
	} else if !foundSendmail && sendmailVal != "" {
		lines = append(lines, "sendmail_path = "+sendmailVal)
	}

	return os.WriteFile(iniPath, []byte(strings.Join(lines, sep)), 0o644)
}

func (m *Manager) load() error {
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		return err
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	var dc diskConfig
	if err := json.Unmarshal(data, &dc); err != nil {
		return err
	}
	pw := ""
	if dc.PasswordEnc != "" {
		if dec, err := decryptSecret(dc.PasswordEnc); err == nil {
			pw = dec
		}
	}
	m.mu.Lock()
	m.cfg = Config{
		Enabled:     dc.Enabled,
		Preset:      dc.Preset,
		Host:        dc.Host,
		Port:        dc.Port,
		Encryption:  dc.Encryption,
		Username:    dc.Username,
		Password:    pw,
		HasPassword: pw != "",
		FromEmail:   dc.FromEmail,
		FromName:    dc.FromName,
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) saveToDisk() error {
	if err := os.MkdirAll(filepath.Dir(m.filePath), 0o755); err != nil {
		return err
	}
	m.mu.RLock()
	c := m.cfg
	m.mu.RUnlock()

	encPw := ""
	if c.Password != "" {
		var err error
		encPw, err = encryptSecret(c.Password)
		if err != nil {
			return err
		}
	}
	dc := diskConfig{
		Enabled:     c.Enabled,
		Preset:      c.Preset,
		Host:        c.Host,
		Port:        c.Port,
		Encryption:  c.Encryption,
		Username:    c.Username,
		PasswordEnc: encPw,
		FromEmail:   c.FromEmail,
		FromName:    c.FromName,
	}
	data, err := json.MarshalIndent(dc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.filePath, data, 0o600)
}

func deriveLocalKey() []byte {
	host, _ := os.Hostname()
	uName := "default"
	if u, err := user.Current(); err == nil && u.Username != "" {
		uName = u.Username
	}
	seed := fmt.Sprintf("opengon-mail-aes256:%s:%s:%s", host, uName, runtime.GOOS)
	sum := sha256.Sum256([]byte(seed))
	return sum[:]
}

func encryptSecret(plain string) (string, error) {
	block, err := aes.NewCipher(deriveLocalKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptSecret(enc string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(deriveLocalKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
