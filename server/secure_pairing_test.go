package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CyL-Cly/CodexRM-Server/protocol"
	"github.com/CyL-Cly/CodexRM-Server/securechannel"
	"github.com/gorilla/websocket"
)

func TestSecurePairingRetryAfterInterruptedHandshake(t *testing.T) {
	s, err := New(Config{DataDir: t.TempDir(), AdminToken: "test-key", RequireSecureClients: true})
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s.Handler())
	t.Cleanup(func() { s.Close(); h.Close() })

	agent, err := s.store.EnrollAgent(protocol.EnrollRequest{InstallationID: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	pair, err := s.store.StartSecurePairing(agent.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	key, err := securechannel.NewKey()
	if err != nil {
		t.Fatal(err)
	}

	claim := func(wantStatus int) protocol.PairClaimResponse {
		t.Helper()
		resp, err := h.Client().Post(h.URL+"/api/v2/client/route", "application/json",
			strings.NewReader(`{"route":"`+pair.PairingCode+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != wantStatus {
			t.Fatalf("claim returned %s, want %d", resp.Status, wantStatus)
		}
		var result protocol.PairClaimResponse
		if wantStatus == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	dial := func(path, token string) *websocket.Conn {
		t.Helper()
		dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
		ws, resp, err := dialer.Dial("ws"+strings.TrimPrefix(h.URL, "http")+path, http.Header{
			"Authorization": []string{"Bearer " + token},
		})
		if err != nil {
			if resp != nil {
				_ = resp.Body.Close()
			}
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ws.Close() })
		_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return ws
	}
	send := func(ws *websocket.Conn, client, step, route string, data []byte) {
		t.Helper()
		err := ws.WriteJSON(protocol.Envelope{
			Type: protocol.TypeSecure, ClientID: client,
			Secure: &protocol.SecureFrame{Step: step, Route: route, Data: data},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	receive := func(ws *websocket.Conn, wantType string) protocol.Envelope {
		t.Helper()
		for {
			var env protocol.Envelope
			if err := ws.ReadJSON(&env); err != nil {
				t.Fatal(err)
			}
			if string(env.Type) == wantType {
				return env
			}
		}
	}
	checkStatus := func(want bool) {
		t.Helper()
		claimed, err := s.store.PairingStatus(agent.AgentID, pair.PairingCode)
		if err != nil || claimed != want {
			t.Fatalf("claimed = %v, error = %v, want %v", claimed, err, want)
		}
	}

	abandoned := claim(http.StatusOK)
	first := dial("/api/v1/client/ws", abandoned.Token)
	receive(first, protocol.TypeWelcome)
	_ = first.Close()
	checkStatus(false)

	agentWS := dial("/api/v1/agent/ws", agent.Token)
	result := claim(http.StatusOK)
	clientWS := dial("/api/v1/client/ws", result.Token)
	receive(clientWS, protocol.TypeWelcome)
	init, err := securechannel.Handshake(true, result.ClientID, pair.PairingCode, key)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := securechannel.Handshake(false, result.ClientID, pair.PairingCode, key)
	if err != nil {
		t.Fatal(err)
	}
	hello, _, _, err := init.WriteMessage(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	send(clientWS, "", protocol.SecureHello, pair.PairingCode, hello)
	received := receive(agentWS, protocol.TypeSecure)
	if received.ClientID != result.ClientID || received.Secure.Step != protocol.SecureHello {
		t.Fatalf("unexpected hello: %+v", received)
	}
	if _, _, _, err := resp.ReadMessage(nil, received.Secure.Data); err != nil {
		t.Fatal(err)
	}
	deviceKey, err := securechannel.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	reply, up, down, err := resp.WriteMessage(nil, deviceKey[:])
	if err != nil {
		t.Fatal(err)
	}
	responder := securechannel.ResponderChannel(up, down)
	send(agentWS, result.ClientID, protocol.SecureReply, "", reply)
	received = receive(clientWS, protocol.TypeSecure)
	if received.Secure.Step != protocol.SecureReply {
		t.Fatalf("unexpected reply: %+v", received)
	}
	_, up, down, err = init.ReadMessage(nil, received.Secure.Data)
	if err != nil {
		t.Fatal(err)
	}
	initiator := securechannel.InitiatorChannel(up, down)
	confirm, err := initiator.Seal([]byte("ready"))
	if err != nil {
		t.Fatal(err)
	}
	send(clientWS, "", protocol.SecureConfirm, "", confirm)
	received = receive(agentWS, protocol.TypeSecure)
	plain, err := responder.Open(received.Secure.Data)
	if err != nil || string(plain) != "ready" {
		t.Fatalf("invalid client confirmation: %v", err)
	}
	checkStatus(false)
	if len(s.store.ListClients(agent.AgentID)) != 0 {
		t.Fatal("unfinished pairing appeared in paired devices")
	}
	if _, err := s.store.AuthenticateClient(result.Token); err == nil {
		t.Fatal("unfinished pairing authenticated as a paired device")
	}

	confirm, err = responder.Seal([]byte("ready"))
	if err != nil {
		t.Fatal(err)
	}
	send(agentWS, result.ClientID, protocol.SecureConfirm, "", confirm)
	received = receive(clientWS, protocol.TypeSecure)
	plain, err = initiator.Open(received.Secure.Data)
	if err != nil || string(plain) != "ready" {
		t.Fatalf("invalid Agent confirmation: %v", err)
	}
	checkStatus(true)
	claim(http.StatusConflict)
	if _, err := s.store.AuthenticateConnectingClient(abandoned.Token); err == nil {
		t.Fatal("abandoned attempt retained its credential")
	}
	clients := s.store.ListClients(agent.AgentID)
	if len(clients) != 1 || clients[0].ClientID != result.ClientID {
		t.Fatalf("paired device count = %d, want the completed device only", len(clients))
	}
	if _, err := s.store.AuthenticateClient(result.Token); err != nil {
		t.Fatal(err)
	}
	_ = clientWS.Close()
	receive(dial("/api/v1/client/ws", result.Token), protocol.TypeWelcome)
}
