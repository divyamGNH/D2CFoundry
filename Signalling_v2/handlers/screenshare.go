package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/D2CFoundry/Signalling_v2/storage"
	"github.com/D2CFoundry/Signalling_v2/websocket"
	"github.com/gorilla/mux"
)

// ScreenShareHandler handles screen share start/stop with single-sharer-per-room enforcement
type ScreenShareHandler struct {
	storage storage.Storage
	hub     *websocket.Hub
}

// NewScreenShareHandler creates a new screen share handler
func NewScreenShareHandler(s storage.Storage, hub *websocket.Hub) *ScreenShareHandler {
	return &ScreenShareHandler{storage: s, hub: hub}
}

// StartScreenShare handles POST /room/{roomId}/{clientId}/screen-share/start
// Sets the client as the current screen sharer; if someone else was sharing, notifies them to stop.
func (h *ScreenShareHandler) StartScreenShare(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]
	clientID := vars["clientId"]
	if roomID == "" || clientID == "" {
		http.Error(w, "roomId and clientId required", http.StatusBadRequest)
		return
	}

	// Verify client is in the room
	ok, err := h.storage.IsClientInRoom(clientID, roomID)
	if err != nil {
		http.Error(w, "Failed to verify client", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "Client not in room", http.StatusForbidden)
		return
	}

	// Try to become the screen sharer; get previous sharer if any
	previousSharer, err := h.storage.StartScreenShare(roomID, clientID)
	if err != nil {
		http.Error(w, "Failed to start screen share", http.StatusInternalServerError)
		return
	}

	// If someone else was sharing, notify them to stop via WebSocket
	if previousSharer != "" && previousSharer != clientID {
		msg := &websocket.WSMessage{
			Type:    "signal",
			From:    "server",
			To:      previousSharer,
			Payload: map[string]string{"action": "stopScreenShare"},
		}
		out, err := websocket.SerializeWSMessage(msg)
		if err == nil {
			h.hub.SendToClient(roomID, previousSharer, out)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":          "ok",
		"previousSharer":  previousSharer,
	})
}

// StopScreenShare handles POST /room/{roomId}/{clientId}/screen-share/stop
// Clears the current screen sharer if it matches the client.
func (h *ScreenShareHandler) StopScreenShare(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]
	clientID := vars["clientId"]
	if roomID == "" || clientID == "" {
		http.Error(w, "roomId and clientId required", http.StatusBadRequest)
		return
	}

	if err := h.storage.StopScreenShare(roomID, clientID); err != nil {
		http.Error(w, "Failed to stop screen share", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
	})
}
