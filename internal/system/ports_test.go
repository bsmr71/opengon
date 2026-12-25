package system

import (
	"net"
	"testing"
)

func TestInspectPortDetectsActiveListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	st := InspectPort(port, "Test")
	if !st.InUse {
		t.Fatalf("expected port %d to be detected as in use", port)
	}
}
