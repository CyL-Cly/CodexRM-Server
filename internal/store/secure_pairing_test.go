package store_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/CyL-Cly/CodexRM-Server/internal/store"
	"github.com/CyL-Cly/CodexRM-Server/protocol"
)

func TestExpiredSecurePairingAttemptLeavesInvitationUsable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := st.EnrollAgent(protocol.EnrollRequest{InstallationID: "pairing-agent"})
	if err != nil {
		t.Fatal(err)
	}
	pair, err := st.StartSecurePairing(agent.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := st.ReserveSecureRoute(pair.PairingCode, "browser", "browser", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PruneInactiveClients(first.ExpiresAt, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AuthenticateConnectingClient(first.Token); !errors.Is(err, store.ErrUnauthorized) {
		t.Fatalf("expired attempt authentication: %v", err)
	}
	retry, _, err := st.ReserveSecureRoute(pair.PairingCode, "browser", "browser", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CompleteSecurePairing("other-agent", retry.ClientID); !errors.Is(err, store.ErrUnauthorized) {
		t.Fatalf("finalization by another Agent: %v", err)
	}
	if err := st.CompleteSecurePairing(agent.AgentID, retry.ClientID); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if c, err := reopened.AuthenticateClient(retry.Token); err != nil || c.ClientID != retry.ClientID || !c.ExpiresAt.IsZero() {
		t.Fatalf("completed device did not persist: %v", err)
	}
	if _, _, err := reopened.ReserveSecureRoute(pair.PairingCode, "browser", "browser", ""); !errors.Is(err, store.ErrAlreadyClaimed) {
		t.Fatalf("completed invitation did not persist: %v", err)
	}
}
