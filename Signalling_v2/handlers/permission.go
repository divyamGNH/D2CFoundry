package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/D2CFoundry/Signalling_v2/storage"
	"github.com/D2CFoundry/Signalling_v2/websocket"
	"github.com/gorilla/mux"
)

// PermissionHandler handles RBAC permission operations (host-only)
type PermissionHandler struct {
	storage storage.Storage
	hub     *websocket.Hub
}

// NewPermissionHandler creates a new permission handler
func NewPermissionHandler(s storage.Storage, hub *websocket.Hub) *PermissionHandler {
	return &PermissionHandler{storage: s, hub: hub}
}

// PermissionResponse is returned for GET requests
type PermissionResponse struct {
	RoomID         string `json:"roomId"`
	ClientID       string `json:"clientId"`
	CanAudio       bool   `json:"canAudio"`
	CanVideo       bool   `json:"canVideo"`
	CanScreenShare bool   `json:"canScreenShare"`
}

// UpdatePermissionRequest is the body for PUT requests
type UpdatePermissionRequest struct {
	CanAudio       *bool `json:"canAudio"`
	CanVideo       *bool `json:"canVideo"`
	CanScreenShare *bool `json:"canScreenShare"`
}

// GetPermissions handles GET /room/{roomId}/{clientId}/permissions
// Any client in the room can read their own permissions.
func (h *PermissionHandler) GetPermissions(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]
	clientID := vars["clientId"]
	if roomID == "" || clientID == "" {
		http.Error(w, "roomId and clientId required", http.StatusBadRequest)
		return
	}

	perm, err := h.storage.GetClientPermissions(roomID, clientID)
	if err != nil {
		http.Error(w, "Permissions not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(PermissionResponse{
		RoomID:         perm.RoomID,
		ClientID:       perm.ClientID,
		CanAudio:       perm.CanAudio,
		CanVideo:       perm.CanVideo,
		CanScreenShare: perm.CanScreenShare,
	})
}

// UpdatePermissions handles PUT /room/{roomId}/{clientId}/permissions?by={hostClientId}
// Only the room host can update another client's permissions.
func (h *PermissionHandler) UpdatePermissions(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]
	targetClientID := vars["clientId"]
	hostClientID := r.URL.Query().Get("by")

	if roomID == "" || targetClientID == "" || hostClientID == "" {
		http.Error(w, "roomId, clientId, and ?by=hostClientId required", http.StatusBadRequest)
		return
	}

	// Verify the requester is the host
	room, err := h.storage.GetRoom(roomID)
	if err != nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}
	if room.HostID != hostClientID {
		http.Error(w, "Only the host can update permissions", http.StatusForbidden)
		return
	}

	// Parse request body
	var req UpdatePermissionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Update permissions
	if err := h.storage.UpdateClientPermissions(roomID, targetClientID, req.CanAudio, req.CanVideo, req.CanScreenShare); err != nil {
		http.Error(w, "Failed to update permissions", http.StatusInternalServerError)
		return
	}

	// Fetch updated permissions to return and notify
	perm, err := h.storage.GetClientPermissions(roomID, targetClientID)
	if err != nil {
		http.Error(w, "Failed to fetch updated permissions", http.StatusInternalServerError)
		return
	}

	// Notify the target client via WebSocket about their updated permissions
	msg := &websocket.WSMessage{
		Type: "signal",
		From: "server",
		To:   targetClientID,
		Payload: map[string]interface{}{
			"action":         "permissionsUpdated",
			"canAudio":       perm.CanAudio,
			"canVideo":       perm.CanVideo,
			"canScreenShare": perm.CanScreenShare,
		},
	}
	out, err := websocket.SerializeWSMessage(msg)
	if err == nil {
		h.hub.SendToClient(roomID, targetClientID, out)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(PermissionResponse{
		RoomID:         perm.RoomID,
		ClientID:       perm.ClientID,
		CanAudio:       perm.CanAudio,
		CanVideo:       perm.CanVideo,
		CanScreenShare: perm.CanScreenShare,
	})
}
