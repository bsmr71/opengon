package supporter

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfflineKeySignVerifyAndPersist(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	tmp := t.TempDir()
	mgr := NewManager(tmp)
	mgr.SetPublicKey(pub)

	for _, tc := range []struct {
		name        string
		tier        Tier
		customBadge string
		label       string
	}{
		{"Andi", TierSupporter, "", "Supporter"},
		{"Siti", TierSponsor, "", "Sponsor"},
		{"Acme ID", TierBacker, "", "Backer"},
		{"Bismar", TierCreator, "", "Founder & Creator"},
		{"Budi", TierVIP, "Best Friend", "Best Friend"},
		{"Rina", TierContributor, "Core Contributor", "Core Contributor"},
		{"Deni", TierBeta, "", "Beta Tester"},
	} {
		key, err := SignKeyWithBadge(priv, tc.name, tc.tier, tc.customBadge)
		if err != nil {
			t.Fatalf("SignKeyWithBadge(%s): %v", tc.tier, err)
		}
		st, err := mgr.Activate(key)
		if err != nil {
			t.Fatalf("Activate(%s): %v", tc.tier, err)
		}
		if !st.Active || st.Name != tc.name || st.Tier != tc.tier || st.TierLabel != tc.label {
			t.Fatalf("unexpected status: %+v", st)
		}

		// Reload from disk and verify persistence (including custom badge label)
		mgr2 := NewManager(tmp)
		mgr2.SetPublicKey(pub)
		if err := mgr2.load(); err != nil {
			t.Fatalf("reload failed: %v", err)
		}
		st2 := mgr2.Status()
		if !st2.Active || st2.Name != tc.name || st2.Tier != tc.tier || st2.TierLabel != tc.label {
			t.Fatalf("reloaded status mismatch: %+v", st2)
		}
	}

	// Tampered key must be rejected
	key, _ := SignKey(priv, "Legit", TierSupporter)
	tampered := key[:len(key)-2] + "AA"
	if tampered == key {
		tampered = key[:len(key)-2] + "BB"
	}
	if _, err := mgr.Activate(tampered); err == nil {
		t.Fatal("expected tampered key to fail verification")
	}

	// Deactivate clears state
	if err := mgr.Deactivate(); err != nil {
		t.Fatalf("Deactivate: %v", err)
	}
	if mgr.Status().Active {
		t.Fatal("expected status inactive after Deactivate")
	}
}

func TestLemonSqueezyValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("license_key") == "VALID-LS-KEY-1234" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"valid":true,"meta":{"customer_name":"Rina","variant_name":"Monthly Sponsor"},"license_key":{"created_at":"2026-12-25T10:00:00Z"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"valid":false,"error":"License key not found"}`))
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir())
	mgr.SetLemonSqueezyEndpoint(srv.URL)

	st, err := mgr.Activate("VALID-LS-KEY-1234")
	if err != nil {
		t.Fatalf("expected valid LS key, got error: %v", err)
	}
	if !st.Active || st.Name != "Rina" || st.Tier != TierSponsor || st.Source != "lemonsqueezy" {
		t.Fatalf("unexpected LS status: %+v", st)
	}

	_, err = mgr.Activate("BAD-KEY")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not found error, got: %v", err)
	}
}
