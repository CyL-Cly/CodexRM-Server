package server

import (
	"log"

	"github.com/CyL-Cly/CodexRM-Server/protocol"
	"github.com/CyL-Cly/CodexRM-Server/securechannel"
)

func (s *Server) forwardSecure(p *peer, env protocol.Envelope) {
	f := env.Secure
	if f == nil {
		return
	}
	clean := protocol.Envelope{Type: protocol.TypeSecure, Secure: f}
	if p.role == protocol.RoleClient {
		if !p.secure || !validSecureClientFrame(f) {
			return
		}
		if p.pairingPending.Load() {
			if f.Step == protocol.SecureData || (f.Step == protocol.SecureHello && f.Route != p.pairingRoute) {
				return
			}
		} else if f.Route != "" {
			return
		}
		clean.ClientID = p.clientID
		s.dispatchClientRPC(p, clean)
		return
	}
	if f.Route != "" || (f.Step == protocol.SecureReply && (len(f.Data) != 48 && len(f.Data) != 80)) ||
		(f.Step == protocol.SecureData && len(f.Data) < 16) ||
		(f.Step == protocol.SecureConfirm && len(f.Data) != 21) ||
		(f.Step != protocol.SecureReply && f.Step != protocol.SecureData && f.Step != protocol.SecureConfirm) {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.clients[env.ClientID]
	if s.agents[p.agentID] == p && c != nil && c.secure && c.agentID == p.agentID {
		paired := false
		if c.pairingPending.Load() {
			switch f.Step {
			case protocol.SecureReply:
				if len(f.Data) != 80 {
					return
				}
			case protocol.SecureConfirm:
				if err := s.store.CompleteSecurePairing(p.agentID, c.clientID); err != nil {
					log.Printf("complete secure pairing: %v", err)
					c.close()
					return
				}
				c.pairingPending.Store(false)
				paired = true
			default:
				return
			}
		}
		if !s.send(c, clean) {
			// Noise records are ordered; losing a frame invalidates the channel.
			c.close()
		}
		if paired {
			s.announceDirectClient(c)
		}
	}
}

func validSecureClientFrame(f *protocol.SecureFrame) bool {
	switch f.Step {
	case protocol.SecureHello:
		return len(f.Data) == 48 && (f.Route == "" || securechannel.ValidRoute(f.Route))
	case protocol.SecureConfirm:
		return f.Route == "" && len(f.Data) == 21
	case protocol.SecureData:
		return f.Route == "" && len(f.Data) >= 16
	default:
		return false
	}
}
