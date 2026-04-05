package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/D2CFoundry/Signalling_v2/models"
	"github.com/D2CFoundry/Signalling_v2/storage"
	"github.com/gorilla/mux"
)

// SignalHandler handles signaling message operations
type SignalHandler struct {
	storage storage.Storage
}

// NewSignalHandler creates a new signal handler
func NewSignalHandler(s storage.Storage) *SignalHandler {
	return &SignalHandler{storage: s}
}

// SendSignal handles POST /signal/{roomId}/{clientId}
// Accepts custom messages and stores them for the target client
// Ensures both sender and receiver are in the same room
func (h *SignalHandler) SendSignal(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]
	fromClientID := vars["clientId"]

	// Validate room exists
	_, err := h.storage.GetRoom(roomID)
	if err != nil {
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}

	// Validate sender client exists and is in the room
	senderClient, err := h.storage.GetClient(fromClientID)
	if err != nil {
		http.Error(w, "Client not found", http.StatusNotFound)
		return
	}

	if senderClient.RoomID != roomID {
		http.Error(w, "Client not in this room", http.StatusBadRequest)
		return
	}

	// Parse request body
	var signalReq models.SignalRequest
	if err := json.NewDecoder(r.Body).Decode(&signalReq); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate message type is not empty
	if signalReq.Type == "" {
		http.Error(w, "Message type is required", http.StatusBadRequest)
		return
	}

	// Validate target client exists
	targetClient, err := h.storage.GetClient(signalReq.To)
	if err != nil {
		http.Error(w, "Target client not found", http.StatusNotFound)
		return
	}

	// Ensure target client is in the same room as sender
	if targetClient.RoomID != roomID {
		http.Error(w, "Target client not in this room. Clients can only send messages to others in the same room", http.StatusBadRequest)
		return
	}

	// Ensure sender is not sending to themselves
	if fromClientID == signalReq.To {
		http.Error(w, "Cannot send message to yourself", http.StatusBadRequest)
		return
	}

	// Store the message
	message, err := h.storage.StoreMessage(
		roomID,
		fromClientID,
		signalReq.To,
		signalReq.Type,
		signalReq.Payload,
	)
	if err != nil {
		http.Error(w, "Failed to store message", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"messageId": message.MessageID,
		"status":    "stored",
	})
}

// GetMessages handles GET /viewroom/{roomId}/{clientId}
// Returns undelivered messages for this client and marks them as delivered
func (h *SignalHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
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

	// Get undelivered messages
	messages, err := h.storage.GetUndeliveredMessages(roomID, clientID)
	if err != nil {
		http.Error(w, "Failed to get messages", http.StatusInternalServerError)
		return
	}

	// Mark messages as delivered
	if len(messages) > 0 {
		if err := h.storage.MarkMessagesDelivered(roomID, clientID); err != nil {
			http.Error(w, "Failed to mark messages as delivered", http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"messages": messages,
	})
}
