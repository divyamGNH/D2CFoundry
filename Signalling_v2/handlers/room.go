package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/D2CFoundry/Signalling_v2/middleware"
	"github.com/D2CFoundry/Signalling_v2/models"
	"github.com/D2CFoundry/Signalling_v2/storage"
	"github.com/D2CFoundry/Signalling_v2/websocket"
	"github.com/gorilla/mux"
)

// RoomHandler handles room-related operations
type RoomHandler struct {
	storage  storage.Storage
	hub      *websocket.Hub
	authRepo storage.AuthRepository // may be nil if auth is disabled
}

// NewRoomHandler creates a new room handler
func NewRoomHandler(s storage.Storage, hub *websocket.Hub, authRepo storage.AuthRepository) *RoomHandler {
	return &RoomHandler{storage: s, hub: hub, authRepo: authRepo}
}

// resolveUserProfile looks up the authenticated user's profile and returns
// (displayName, userID, avatarURL). Falls back to the request body name if the user
// lookup fails or authRepo is nil.
func (h *RoomHandler) resolveUserProfile(r *http.Request, bodyName string) (name, userID, avatarURL string) {
	userID = middleware.GetUserID(r)

	if userID != "" && h.authRepo != nil {
		user, err := h.authRepo.GetUserByID(userID)
		if err == nil {
			// Build display name from profile if body name is empty
			if bodyName == "" {
				parts := []string{}
				if user.FirstName != nil && *user.FirstName != "" {
					parts = append(parts, *user.FirstName)
				}
				if user.LastName != nil && *user.LastName != "" {
					parts = append(parts, *user.LastName)
				}
				bodyName = strings.Join(parts, " ")
			}
			if user.AvatarURL != nil {
				avatarURL = *user.AvatarURL
			}
		}
	}

	return bodyName, userID, avatarURL
}

// CreateRoom handles POST /createroom
// Creates a new room and generates a host client
func (h *RoomHandler) CreateRoom(w http.ResponseWriter, r *http.Request) {
	// Parse request body
	var req models.CreateRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// If body is empty or invalid, use empty name
		req.Name = ""
	}

	// Resolve user identity from JWT + optional body name
	name, userID, avatarURL := h.resolveUserProfile(r, req.Name)

	// Create the room first (hostID will be set after client creation)
	room, err := h.storage.CreateRoom("")
	if err != nil {
		http.Error(w, "Failed to create room", http.StatusInternalServerError)
		return
	}

	// Create the host client in the room with name
	hostClient, err := h.storage.CreateClient(room.RoomID, name, userID, avatarURL)
	if err != nil {
		// Clean up room if client creation fails
		_ = h.storage.DeleteRoom(room.RoomID)
		http.Error(w, "Failed to create host client", http.StatusInternalServerError)
		return
	}

	// Update room's host ID in the database
	if err := h.storage.UpdateRoomHostID(room.RoomID, hostClient.ClientID); err != nil {
		_ = h.storage.DeleteClient(hostClient.ClientID)
		_ = h.storage.DeleteRoom(room.RoomID)
		http.Error(w, "Failed to update room host ID", http.StatusInternalServerError)
		return
	}

	// Create default permissions for the host
	if err := h.storage.CreateDefaultPermissions(room.RoomID, hostClient.ClientID); err != nil {
		log.Printf("Failed to create default permissions for host %s: %v", hostClient.ClientID, err)
	}

	response := models.CreateRoomResponse{
		RoomID:   room.RoomID,
		ClientID: hostClient.ClientID,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// JoinRoom handles POST /joinroom/{roomId}
// Joins an existing room and creates a join message
func (h *RoomHandler) JoinRoom(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]

	// Validate room exists
	_, err := h.storage.GetRoom(roomID)
	if err != nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Parse request body
	var req models.JoinRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// If body is empty or invalid, use empty name
		req.Name = ""
	}

	// Resolve user identity from JWT + optional body name
	name, userID, avatarURL := h.resolveUserProfile(r, req.Name)

	// Create new client with name
	client, err := h.storage.CreateClient(roomID, name, userID, avatarURL)
	if err != nil {
		http.Error(w, "Failed to join room", http.StatusInternalServerError)
		return
	}

	// Create default permissions for the new client
	if err := h.storage.CreateDefaultPermissions(roomID, client.ClientID); err != nil {
		log.Printf("Failed to create default permissions for client %s: %v", client.ClientID, err)
	}

	// Get all existing clients in the room to notify them
	existingClients, err := h.storage.GetRoomClients(roomID)
	if err != nil {
		http.Error(w, "Failed to get room clients", http.StatusInternalServerError)
		return
	}

	// Send a "join" WebSocket message to each existing client
	// This allows existing clients to know a new peer has joined in real-time
	for _, existingClient := range existingClients {
		if existingClient.ClientID != client.ClientID {
			msg := &websocket.WSMessage{
				Type: "signal",
				From: "server",
				To:   existingClient.ClientID,
				Payload: map[string]string{
					"action":          "join",
					"newClientId":     client.ClientID,
					"newClientName":   client.Name,
					"newClientAvatar": client.AvatarURL,
				},
			}
			out, err := websocket.SerializeWSMessage(msg)
			if err == nil {
				h.hub.SendToClient(roomID, existingClient.ClientID, out)
			}
		}
	}

	response := models.JoinRoomResponse{
		RoomID:   roomID,
		ClientID: client.ClientID,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// ViewRoom handles GET /viewroom/{roomId}
// Returns list of currently connected clients with their names, avatars, and hostId
func (h *RoomHandler) ViewRoom(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]

	// Validate room exists
	room, err := h.storage.GetRoom(roomID)
	if err != nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Get all clients in the room
	clientInfos, err := h.storage.GetRoomClients(roomID)
	if err != nil {
		http.Error(w, "Failed to get room clients", http.StatusInternalServerError)
		return
	}

	response := models.RoomView{
		RoomID:  roomID,
		HostID:  room.HostID,
		Clients: clientInfos,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// LeaveRoom handles DELETE /leaveroom/{roomId}/{clientId}
// Removes a client from a room and notifies other clients
func (h *RoomHandler) LeaveRoom(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]
	clientID := vars["clientId"]

	// Validate room exists
	_, err := h.storage.GetRoom(roomID)
	if err != nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Validate client exists and is in the room
	client, err := h.storage.GetClient(clientID)
	if err != nil {
		http.Error(w, "Client not found", http.StatusNotFound)
		return
	}

	if client.RoomID != roomID {
		http.Error(w, "Client not in this room", http.StatusBadRequest)
		return
	}

	// Get all other clients in the room to notify them
	existingClients, err := h.storage.GetRoomClients(roomID)
	if err != nil {
		http.Error(w, "Failed to get room clients", http.StatusInternalServerError)
		return
	}

	// Send a "leave" WebSocket message to each other client
	for _, existingClient := range existingClients {
		if existingClient.ClientID != clientID {
			msg := &websocket.WSMessage{
				Type: "signal",
				From: "server",
				To:   existingClient.ClientID,
				Payload: map[string]string{
					"action":         "leave",
					"leftClientId":   clientID,
					"leftClientName": client.Name,
				},
			}
			out, err := websocket.SerializeWSMessage(msg)
			if err == nil {
				h.hub.SendToClient(roomID, existingClient.ClientID, out)
			}
		}
	}

	// Check if leaving client is the host — if so, transfer host
	room, err := h.storage.GetRoom(roomID)
	if err != nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Delete the client
	if err := h.storage.DeleteClient(clientID); err != nil {
		http.Error(w, "Failed to leave room", http.StatusInternalServerError)
		return
	}

	// Clean up screen share if the leaving client was the active sharer
	_ = h.storage.StopScreenShare(roomID, clientID)

	// Clean up permissions for the leaving client
	_ = h.storage.DeleteClientPermissions(roomID, clientID)

	// Check if room is now empty and delete it if so
	remainingClients, err := h.storage.GetRoomClients(roomID)
	if err != nil {
		remainingClients = []models.ClientInfo{}
	}

	if len(remainingClients) == 0 {
		_ = h.storage.DeleteRoom(roomID)
	} else if room.HostID == clientID {
		// Host is leaving — transfer to the next oldest client
		newHostID, err := h.storage.GetNextHost(roomID, clientID)
		if err == nil && newHostID != "" {
			_ = h.storage.UpdateRoomHostID(roomID, newHostID)
			log.Printf("Host transferred from %s to %s in room %s", clientID, newHostID, roomID)

			// Notify ALL clients in the room about the new host via WebSocket
			for _, c := range remainingClients {
				msg := &websocket.WSMessage{
					Type:    "signal",
					From:    "server",
					To:      c.ClientID,
					Payload: map[string]string{"action": "hostChanged", "newHostId": newHostID},
				}
				out, err := websocket.SerializeWSMessage(msg)
				if err == nil {
					h.hub.SendToClient(roomID, c.ClientID, out)
				}
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "left",
		"message": "Successfully left the room",
	})
}
