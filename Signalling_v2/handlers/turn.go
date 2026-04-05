package handlers

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/D2CFoundry/Signalling_v2/storage"
	"github.com/gorilla/mux"
)

const turnCredentialTTL = 3600 // 1 hour in seconds

// TurnCredentialsHandler handles TURN time-limited credentials
type TurnCredentialsHandler struct {
	storage      storage.Storage
	secret       string
	turnUsers    string // "username=password" pairs (comma-separated), used when secret is empty
	turnPublicIP string
	turnPort     string
}

// NewTurnCredentialsHandler creates a handler for TURN credentials
func NewTurnCredentialsHandler(s storage.Storage, secret, turnPublicIP, turnPort, turnUsers string) *TurnCredentialsHandler {
	return &TurnCredentialsHandler{
		storage:      s,
		secret:       secret,
		turnUsers:    turnUsers,
		turnPublicIP: turnPublicIP,
		turnPort:     turnPort,
	}
}

// TurnCredentialsResponse is the JSON response for TURN credentials
type TurnCredentialsResponse struct {
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
	Urls       []string `json:"urls"`
	TTL        int      `json:"ttl"`
}

// GetTurnCredentials handles GET /room/{roomId}/{clientId}/turn-credentials
// Returns TURN credentials only if the client is in the room.
// When TURN_SECRET is set, issues time-limited HMAC-SHA1 tokens.
// When TURN_SECRET is not set, returns the first static user from TURN_USERS.
func (h *TurnCredentialsHandler) GetTurnCredentials(w http.ResponseWriter, r *http.Request) {
	if h.turnPublicIP == "" {
		http.Error(w, "TURN server not configured", http.StatusServiceUnavailable)
		return
	}
	if h.secret == "" && h.turnUsers == "" {
		http.Error(w, "TURN credentials not configured (set TURN_SECRET or TURN_USERS)", http.StatusServiceUnavailable)
		return
	}

	vars := mux.Vars(r)
	roomID := vars["roomId"]
	clientID := vars["clientId"]
	if roomID == "" || clientID == "" {
		http.Error(w, "roomId and clientId required", http.StatusBadRequest)
		return
	}

	// Only issue credentials if the client is in the room
	ok, err := h.storage.IsClientInRoom(clientID, roomID)
	if err != nil {
		http.Error(w, "Failed to verify client", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "Client not in room", http.StatusForbidden)
		return
	}

	var username, password string

	if h.secret != "" {
		// Time-limited HMAC-SHA1 token auth
		expireAt := time.Now().Add(time.Duration(turnCredentialTTL) * time.Second).Unix()
		username = strconv.FormatInt(expireAt, 10) + ":" + clientID
		mac := hmac.New(sha1.New, []byte(h.secret))
		mac.Write([]byte(username))
		password = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	} else {
		// Static credentials: use the first user=pass pair from TURN_USERS
		first := strings.SplitN(h.turnUsers, ",", 2)[0]
		parts := strings.SplitN(strings.TrimSpace(first), "=", 2)
		if len(parts) != 2 {
			http.Error(w, "TURN_USERS format invalid (expected user=pass)", http.StatusInternalServerError)
			return
		}
		username = parts[0]
		password = parts[1]
	}

	turnURL := "turn:" + h.turnPublicIP + ":" + h.turnPort + "?transport=udp"
	resp := TurnCredentialsResponse{
		Username:   username,
		Credential: password,
		Urls:       []string{turnURL},
		TTL:        turnCredentialTTL,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
