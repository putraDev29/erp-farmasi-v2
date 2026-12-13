package services

import (
	"encoding/json"

	"github.com/google/uuid"
)

// SendToUsersWeb: seperti SendToUsers, tapi hanya ke tab web ERP (bukan HP).
func (h *realtimeHub) SendToUsersWeb(userIDs []uuid.UUID, payload interface{}) {
	msg, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, id := range userIDs {
		for cl := range h.clients[id] {
			if !cl.web {
				continue
			}
			select {
			case cl.send <- msg:
			default:
			}
		}
	}
}
