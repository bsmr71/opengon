package supporter

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Tier represents a supporter level.
type Tier string

const (
	TierNone        Tier = ""
	TierSupporter   Tier = "supporter"
	TierSponsor     Tier = "sponsor"
	TierBacker      Tier = "backer"
	TierCreator     Tier = "creator"
	TierCore        Tier = "core"
	TierContributor Tier = "contributor"
	TierVIP         Tier = "vip"
	TierBeta        Tier = "beta"
)

// DefaultPublicKeyHex is the Ed25519 public key used to verify offline signed supporter keys.
// The corresponding private key is kept strictly outside the repository (opengon-supporter.key).
const DefaultPublicKeyHex = "9fedbc9ec7b685c38364c2ec409ff1b8b49ed98c15a7543961f22d403c82485a"

// DonationLinks holds all official donation & sponsor URLs for OpenGon.
// Update Mayar / LemonSqueezy / Saweria links here whenever your accounts are ready.
type DonationLinks struct {
	GitHubSponsors string `json:"githubSponsors"`
	Mayar          string `json:"mayar"`
	LemonSqueezy   string `json:"lemonSqueezy"`
	Saweria        string `json:"saweria"`
	RepoURL        string `json:"repoUrl"`
}

// GetDonationLinks returns the configured donation endpoints.
func GetDonationLinks() DonationLinks {
	return DonationLinks{
		GitHubSponsors: "https://github.com/sponsors/bsmr71",
		Mayar:          "",
		LemonSqueezy:   "",
		Saweria:        "",
		RepoURL:        "https://github.com/bsmr71/opengon",
	}
}

// KeyPayload is the signed JSON payload inside an offline Ed25519 supporter/special badge key.
type KeyPayload struct {
	Name     string `json:"n"`
	Tier     Tier   `json:"t"`
	IssuedAt string `json:"i"`
	Badge    string `json:"b,omitempty"`
}

// Status represents the active supporter state shown in the desktop UI.
type Status struct {
	Active      bool   `json:"active"`
	Tier        Tier   `json:"tier"`
	TierLabel   string `json:"tierLabel"`
	Name        string `json:"name"`
	Source      string `json:"source"` // "offline-key" or "lemonsqueezy"
	IssuedAt    string `json:"issuedAt"`
	ActivatedAt string `json:"activatedAt"`
	KeyMask     string `json:"keyMask"`
}

type storedState struct {
	Key    string `json:"key"`
	Status Status `json:"status"`
}

// Manager persists and verifies supporter keys locally.
type Manager struct {
	mu          sync.RWMutex
	filePath    string
	pubKey      ed25519.PublicKey
	state       storedState
	lsEndpoint  string
	httpClient  *http.Client
}

// NewManager creates a supporter manager storing state at <rootDir>/usr/supporter.json.
func NewManager(rootDir string) *Manager {
	pub, _ := hex.DecodeString(DefaultPublicKeyHex)
	var edPub ed25519.PublicKey
	if len(pub) == ed25519.PublicKeySize {
		edPub = ed25519.PublicKey(pub)
	}
	m := &Manager{
		filePath:   filepath.Join(rootDir, "usr", "supporter.json"),
		pubKey:     edPub,
		lsEndpoint: "https://api.lemonsqueezy.com/v1/licenses/validate",
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
	_ = m.load()
	return m
}

// SetPublicKey overrides the verification public key (useful for unit tests).
func (m *Manager) SetPublicKey(pub ed25519.PublicKey) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pubKey = pub
}

// SetLemonSqueezyEndpoint overrides the Lemon Squeezy validation URL (for tests).
func (m *Manager) SetLemonSqueezyEndpoint(endpoint string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lsEndpoint = endpoint
}

// Status returns the current supporter status.
func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.state.Status
}

// Activate validates either an offline Ed25519 key (OG-...) or a Lemon Squeezy license key.
func (m *Manager) Activate(rawKey string) (Status, error) {
	key := strings.TrimSpace(rawKey)
	if key == "" {
		return Status{}, errors.New("supporter key cannot be empty")
	}

	var st Status
	var err error
	if strings.HasPrefix(strings.ToUpper(key), "OG-") {
		st, err = m.verifyOfflineKey(key)
	} else {
		st, err = m.verifyLemonSqueezy(key)
	}
	if err != nil {
		return Status{}, err
	}

	st.Active = true
	if strings.TrimSpace(st.TierLabel) == "" {
		st.TierLabel = FormatTierLabel(st.Tier)
	}
	st.ActivatedAt = time.Now().Format("2006-01-02")
	st.KeyMask = maskKey(key)

	m.mu.Lock()
	m.state = storedState{Key: key, Status: st}
	m.mu.Unlock()

	if err := m.save(); err != nil {
		return st, fmt.Errorf("verified key but failed to save: %w", err)
	}
	return st, nil
}

// Deactivate clears the stored supporter key.
func (m *Manager) Deactivate() error {
	m.mu.Lock()
	m.state = storedState{}
	m.mu.Unlock()
	if err := os.Remove(m.filePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// SignKey generates an offline Ed25519 supporter key for the given name & tier.
func SignKey(priv ed25519.PrivateKey, name string, tier Tier) (string, error) {
	return SignKeyWithBadge(priv, name, tier, "")
}

// SignKeyWithBadge generates an offline Ed25519 key with an optional custom badge label.
func SignKeyWithBadge(priv ed25519.PrivateKey, name string, tier Tier, customBadge string) (string, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return "", errors.New("invalid Ed25519 private key size")
	}
	tier = NormalizeTier(string(tier))
	if tier == TierNone {
		return "", errors.New("invalid tier")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "OpenGon Supporter"
	}
	badge := strings.TrimSpace(customBadge)
	if len(badge) > 48 {
		badge = badge[:48]
	}

	payload := KeyPayload{
		Name:     name,
		Tier:     tier,
		IssuedAt: time.Now().UTC().Format("2006-01-02"),
		Badge:    badge,
	}
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	b64Payload := base64.RawURLEncoding.EncodeToString(rawJSON)
	sig := ed25519.Sign(priv, []byte(b64Payload))
	b64Sig := base64.RawURLEncoding.EncodeToString(sig)

	prefix := "SUP"
	switch tier {
	case TierSponsor:
		prefix = "SPO"
	case TierBacker:
		prefix = "BCK"
	case TierCreator:
		prefix = "CRE"
	case TierCore:
		prefix = "COR"
	case TierContributor:
		prefix = "CTB"
	case TierVIP:
		prefix = "VIP"
	case TierBeta:
		prefix = "BTA"
	}
	return fmt.Sprintf("OG-%s-%s.%s", prefix, b64Payload, b64Sig), nil
}

// VerifyOfflineKeyWithPub verifies an OG-* key against the provided public key.
func VerifyOfflineKeyWithPub(key string, pub ed25519.PublicKey) (Status, error) {
	if len(pub) != ed25519.PublicKeySize {
		return Status{}, errors.New("supporter public key is not configured")
	}
	parts := strings.SplitN(strings.TrimSpace(key), "-", 3)
	if len(parts) != 3 || strings.ToUpper(parts[0]) != "OG" {
		return Status{}, errors.New("invalid supporter key format")
	}
	bodyParts := strings.Split(parts[2], ".")
	if len(bodyParts) != 2 {
		return Status{}, errors.New("malformed supporter key signature")
	}
	b64Payload, b64Sig := bodyParts[0], bodyParts[1]
	sig, err := base64.RawURLEncoding.DecodeString(b64Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Status{}, errors.New("invalid supporter key signature encoding")
	}
	if !ed25519.Verify(pub, []byte(b64Payload), sig) {
		return Status{}, errors.New("supporter key signature verification failed")
	}

	rawJSON, err := base64.RawURLEncoding.DecodeString(b64Payload)
	if err != nil {
		return Status{}, errors.New("invalid supporter key payload")
	}
	var payload KeyPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return Status{}, errors.New("corrupted supporter key payload")
	}
	tier := NormalizeTier(string(payload.Tier))
	if tier == TierNone {
		tier = TierSupporter
	}
	name := strings.TrimSpace(payload.Name)
	if name == "" {
		name = "OpenGon Supporter"
	}
	label := strings.TrimSpace(payload.Badge)
	if label == "" {
		label = FormatTierLabel(tier)
	}
	return Status{
		Active:    true,
		Tier:      tier,
		TierLabel: label,
		Name:      name,
		Source:    "offline-key",
		IssuedAt:  payload.IssuedAt,
	}, nil
}

func (m *Manager) verifyOfflineKey(key string) (Status, error) {
	m.mu.RLock()
	pub := m.pubKey
	m.mu.RUnlock()
	return VerifyOfflineKeyWithPub(key, pub)
}

func (m *Manager) verifyLemonSqueezy(key string) (Status, error) {
	m.mu.RLock()
	endpoint := m.lsEndpoint
	client := m.httpClient
	m.mu.RUnlock()

	form := url.Values{}
	form.Set("license_key", key)
	req, err := http.NewRequest("POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Status{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return Status{}, fmt.Errorf("could not reach Lemon Squeezy API: %w", err)
	}
	defer resp.Body.Close()

	var lsResp struct {
		Valid bool   `json:"valid"`
		Error string `json:"error"`
		Meta  struct {
			CustomerName string `json:"customer_name"`
			VariantName  string `json:"variant_name"`
			ProductName  string `json:"product_name"`
		} `json:"meta"`
		LicenseKey struct {
			CreatedAt string `json:"created_at"`
		} `json:"license_key"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&lsResp); err != nil {
		return Status{}, errors.New("invalid response from Lemon Squeezy")
	}
	if !lsResp.Valid {
		if lsResp.Error != "" {
			return Status{}, fmt.Errorf("license invalid: %s", lsResp.Error)
		}
		return Status{}, errors.New("invalid or expired Lemon Squeezy license key")
	}

	tier := inferTierFromName(lsResp.Meta.VariantName + " " + lsResp.Meta.ProductName)
	name := strings.TrimSpace(lsResp.Meta.CustomerName)
	if name == "" {
		name = "OpenGon Supporter"
	}
	issued := lsResp.LicenseKey.CreatedAt
	if len(issued) >= 10 {
		issued = issued[:10]
	}

	return Status{
		Active:    true,
		Tier:      tier,
		TierLabel: FormatTierLabel(tier),
		Name:      name,
		Source:    "lemonsqueezy",
		IssuedAt:  issued,
	}, nil
}

// NormalizeTier converts string input into a valid Tier.
func NormalizeTier(raw string) Tier {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "supporter", "sup":
		return TierSupporter
	case "sponsor", "spo", "monthly":
		return TierSponsor
	case "backer", "company", "business", "bck":
		return TierBacker
	case "creator", "cre", "founder", "owner":
		return TierCreator
	case "core", "cor", "team", "maintainer":
		return TierCore
	case "contributor", "ctb", "contrib":
		return TierContributor
	case "vip", "friend", "inner-circle":
		return TierVIP
	case "beta", "bta", "tester", "early-adopter":
		return TierBeta
	default:
		return TierNone
	}
}

// FormatTierLabel returns a human-friendly badge label.
func FormatTierLabel(t Tier) string {
	switch t {
	case TierBacker:
		return "Backer"
	case TierSponsor:
		return "Sponsor"
	case TierSupporter:
		return "Supporter"
	case TierCreator:
		return "Founder & Creator"
	case TierCore:
		return "Core Team"
	case TierContributor:
		return "Contributor"
	case TierVIP:
		return "VIP / Friend"
	case TierBeta:
		return "Beta Tester"
	default:
		return ""
	}
}

func inferTierFromName(s string) Tier {
	low := strings.ToLower(s)
	if strings.Contains(low, "backer") || strings.Contains(low, "company") || strings.Contains(low, "business") {
		return TierBacker
	}
	if strings.Contains(low, "sponsor") || strings.Contains(low, "monthly") {
		return TierSponsor
	}
	return TierSupporter
}

func maskKey(key string) string {
	if len(key) <= 12 {
		return key
	}
	return key[:8] + "..." + key[len(key)-4:]
}

func (m *Manager) load() error {
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		return err
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	var st storedState
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	// Re-verify offline keys on load so tampered local JSON cannot spoof a badge
	if st.Status.Source == "offline-key" && st.Key != "" {
		verified, err := m.verifyOfflineKey(st.Key)
		if err != nil {
			return err
		}
		st.Status.Tier = verified.Tier
		st.Status.TierLabel = verified.TierLabel
		st.Status.Name = verified.Name
		st.Status.Active = true
	}
	m.mu.Lock()
	m.state = st
	m.mu.Unlock()
	return nil
}

func (m *Manager) save() error {
	if err := os.MkdirAll(filepath.Dir(m.filePath), 0o755); err != nil {
		return err
	}
	m.mu.RLock()
	data, err := json.MarshalIndent(m.state, "", "  ")
	m.mu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(m.filePath, data, 0o644)
}
