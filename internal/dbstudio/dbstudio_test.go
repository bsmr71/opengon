package dbstudio

import "testing"

func TestSessionCRUDAndSanitize(t *testing.T) {
	tmp := t.TempDir()
	mgr := NewManager(tmp)

	// Should initialize with 2 defaults (MySQL & PostgreSQL)
	initial := mgr.ListSessions()
	if len(initial) != 2 {
		t.Fatalf("expected 2 default sessions, got %d", len(initial))
	}

	// Save a new PostgreSQL session
	list, err := mgr.SaveSession(Session{
		Name:   "jdih",
		Driver: "postgres",
		Host:   "127.0.0.1",
		Port:   5432,
		User:   "postgres",
	})
	if err != nil {
		t.Fatalf("SaveSession failed: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 sessions after save, got %d", len(list))
	}

	// Delete the newly added session
	var jdihID string
	for _, s := range list {
		if s.Name == "jdih" {
			jdihID = s.ID
		}
	}
	afterDel, err := mgr.DeleteSession(jdihID)
	if err != nil || len(afterDel) != 2 {
		t.Fatalf("DeleteSession failed: len=%d err=%v", len(afterDel), err)
	}

	// Verify SQL identifier sanitization blocks injection payloads
	if got := sanitizeIdent("users; DROP TABLE x;--"); got != "usersDROPTABLEx--" {
		t.Fatalf("unexpected sanitized ident: %q", got)
	}
}
