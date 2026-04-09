package websocket

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/D2CFoundry/Signalling_v2/auth"
	"github.com/D2CFoundry/Signalling_v2/sfu"
	"github.com/D2CFoundry/Signalling_v2/storage"
	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  16384,
	WriteBufferSize: 16384,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins in development
	},
}

// Handler handles WebSocket connections
type Handler struct {
	Hub       *Hub
	Storage   storage.Storage
	SFUClient *sfu.Client // nil when SFU integration is disabled
	jwtSecret string      // if non-empty, WS upgrades require ?token=<JWT>
}

// NewHandler creates a new WebSocket handler
func NewHandler(hub *Hub, storage storage.Storage, jwtSecret string) *Handler {
	return &Handler{
		Hub:       hub,
		Storage:   storage,
		jwtSecret: jwtSecret,
	}
}

// NewHandlerWithSFU creates a new WebSocket handler with SFU integration enabled.
func NewHandlerWithSFU(hub *Hub, store storage.Storage, sfuClient *sfu.Client, jwtSecret string) *Handler {
	return &Handler{
		Hub:       hub,
		Storage:   store,
		SFUClient: sfuClient,
		jwtSecret: jwtSecret,
	}
}

// ServeWS handles WebSocket upgrade and message routing
func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	log.Println("[ServeWS] CALLED: Processing WebSocket upgrade request")
	vars := mux.Vars(r)
	roomID := vars["roomId"]
	clientID := vars["clientId"]
	log.Printf("[ServeWS] roomId=%s, clientId=%s", roomID, clientID)

	if roomID == "" || clientID == "" {
		log.Println("[ServeWS] ERROR: missing roomId or clientId")
		http.Error(w, "roomId and clientId required", http.StatusBadRequest)
		return
	}

	// Authenticate WebSocket upgrade via ?token=<JWT> query parameter
	if h.jwtSecret != "" {
		log.Println("[ServeWS] Checking JWT token validation")
		token := r.URL.Query().Get("token")
		if token == "" {
			log.Println("[ServeWS] ERROR: token not provided")
			http.Error(w, `{"error":"token query parameter required"}`, http.StatusUnauthorized)
			return
		}
		if _, err := auth.ValidateAccessToken(token, h.jwtSecret); err != nil {
			log.Printf("[ServeWS] ERROR: token validation failed: %v", err)
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}
		log.Println("[ServeWS] Token validated successfully")
	} else {
		log.Println("[ServeWS] No JWT secret configured, skipping token validation")
	}

	// Validate room exists
	log.Printf("[ServeWS] Validating room exists: %s", roomID)
	_, err := h.Storage.GetRoom(roomID)
	if err != nil {
		log.Printf("[ServeWS] ERROR: Room not found: %s", roomID)
		http.Error(w, "Room not found", http.StatusNotFound)
		return
	}
	log.Printf("[ServeWS] Room validated: %s", roomID)

	// Validate client exists and is in the room
	log.Printf("[ServeWS] Validating client exists: %s", clientID)
	client, err := h.Storage.GetClient(clientID)
	if err != nil {
		log.Printf("[ServeWS] ERROR: Client not found: %s", clientID)
		http.Error(w, "Client not found", http.StatusNotFound)
		return
	}
	if client.RoomID != roomID {
		log.Printf("[ServeWS] ERROR: Client %s not in room %s", clientID, roomID)
		http.Error(w, "Client not in this room", http.StatusBadRequest)
		return
	}
	log.Printf("[ServeWS] Client validated: %s in room %s", clientID, roomID)

	log.Printf("[ServeWS] Attempting WebSocket upgrade for client %s", clientID)
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ServeWS] ERROR: WebSocket upgrade failed: %v", err)
		return
	}
	log.Printf("[ServeWS] WebSocket upgrade SUCCESS for client %s", clientID)

	wsClient := &Client{
		Conn:     conn,
		RoomID:   roomID,
		ClientID: clientID,
		Send:     make(chan []byte, 256),
		Hub:      h.Hub,
	}
	log.Printf("[ServeWS] Created WebSocket client: %s", clientID)
	h.Hub.Register(wsClient)
	log.Printf("[ServeWS] Registered client in hub: %s", clientID)

	go wsClient.Run()
	log.Printf("[ServeWS] Started wsClient.Run() goroutine for: %s", clientID)
	go h.readPump(wsClient)
	log.Printf("[ServeWS] Started readPump goroutine for: %s", clientID)
}

// readPump reads messages from the WebSocket connection and routes them.
// SFU message types (sfu-join, sfu-offer, sfu-answer, sfu-ice, sfu-subscribe,
// sfu-unsubscribe) are handled locally; all other types are forwarded peer-to-peer.
func (h *Handler) readPump(c *Client) {
	log.Printf("[readPump] STARTED for client: %s in room: %s", c.ClientID, c.RoomID)
	defer func() {
		c.cleanup()

		// Notify the SFU that this client has left.
		if h.SFUClient != nil {
			if err := h.SFUClient.Leave(c.RoomID, c.ClientID); err != nil {
				log.Printf("SFU leave error (room=%s client=%s): %v", c.RoomID, c.ClientID, err)
			}
		}
	}()

	// Configure read deadline and pong handler for heartbeat detection.
	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		log.Printf("[readPump] Waiting for message from client: %s", c.ClientID)
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure, websocket.CloseNormalClosure) {
				log.Printf("[readPump] WebSocket connection closed for %s: %v", c.ClientID, err)
			}
			break
		}
		log.Printf("[readPump] Received message from %s: %d bytes", c.ClientID, len(message))

		msg, err := ParseWSMessage(message)
		if err != nil {
			log.Printf("[readPump] ERROR parsing message from %s: %v", c.ClientID, err)
			continue
		}
		log.Printf("[readPump] Parsed message type=%s from client=%s", msg.Type, c.ClientID)

		// Always overwrite the sender identity — clients cannot spoof "from".
		msg.From = c.ClientID
		log.Printf("[readPump] Message after sender override: from=%s to=%s type=%s", msg.From, msg.To, msg.Type)

		// Route SFU message types when the SFU client is configured.
		if h.SFUClient != nil {
			handled, err := h.handleSFUMessage(c, msg)
			if err != nil {
				log.Printf("SFU handler error (type=%s room=%s client=%s): %v", msg.Type, c.RoomID, c.ClientID, err)
				h.sendErrorToClient(c, msg.Type, err.Error())
				continue
			}
			if handled {
				continue
			}
		}

		// --- Standard peer-to-peer relay ---

		if msg.To == "" {
			log.Printf("WebSocket message missing 'to' field: type=%s", msg.Type)
			continue
		}

		// Validate target client is in the same room
		targetClient, err := h.Storage.GetClient(msg.To)
		if err != nil {
			log.Printf("WebSocket target client not found: %s", msg.To)
			continue
		}
		if targetClient.RoomID != c.RoomID {
			log.Printf("WebSocket target client not in room: %s", msg.To)
			continue
		}

		out, err := SerializeWSMessage(msg)
		if err != nil {
			log.Printf("WebSocket serialize error: %v", err)
			continue
		}

		if !h.Hub.SendToClient(c.RoomID, msg.To, out) {
			log.Printf("WebSocket could not deliver to client %s (not connected?)", msg.To)
		}
	}
}

// handleSFUMessage processes SFU-specific WS message types.
// Returns (true, nil) when the message was consumed, (true, err) on SFU failure,
// and (false, nil) when the message type is not an SFU type.
func (h *Handler) handleSFUMessage(c *Client, msg *WSMessage) (bool, error) {
	switch msg.Type {

	case "sfu-join":
		_, err := h.SFUClient.Join(c.RoomID, c.ClientID)
		if err != nil {
			return true, err
		}
		log.Printf("SFU join ok (room=%s client=%s)", c.RoomID, c.ClientID)

		// Renegotiation: a new publisher just joined.
		// Check every OTHER client already in the room for a pending SFU offer
		// and push it to them so they can renegotiate and receive the new tracks.
		go h.pushPendingOffers(c.RoomID, c.ClientID)

		return true, nil

	case "sfu-offer":
		sdp, err := extractSDP(msg.Payload)
		if err != nil {
			return true, err
		}
		answer, err := h.SFUClient.Offer(c.RoomID, c.ClientID, sdp)
		if err != nil {
			return true, err
		}
		// Forward the SFU answer SDP back to the same client.
		reply := &WSMessage{
			Type:    "sfu-answer",
			From:    "server",
			To:      c.ClientID,
			Payload: answer.SDP,
		}
		out, err := SerializeWSMessage(reply)
		if err != nil {
			return true, err
		}
		if !h.Hub.SendToClient(c.RoomID, c.ClientID, out) {
			log.Printf("SFU answer: could not deliver to client %s", c.ClientID)
		}

		// Renegotiation: the publisher's tracks are now registered in the SFU.
		// The SFU may have created pending offers for existing subscribers.
		// Check all other clients in the room and push any pending offer to them.
		go h.pushPendingOffers(c.RoomID, c.ClientID)

		return true, nil

	case "sfu-answer":
		sdp, err := extractSDP(msg.Payload)
		if err != nil {
			return true, err
		}
		if err := h.SFUClient.Answer(c.RoomID, c.ClientID, sdp); err != nil {
			return true, err
		}
		return true, nil

	case "sfu-ice":
		candidate, err := extractICECandidate(msg.Payload)
		if err != nil {
			return true, err
		}
		if err := h.SFUClient.ICE(c.RoomID, c.ClientID, candidate); err != nil {
			return true, err
		}
		return true, nil

	case "sfu-subscribe":
		target, err := extractTargetClientID(msg.Payload)
		if err != nil {
			return true, err
		}
		if _, err := h.SFUClient.Subscribe(c.RoomID, c.ClientID, target); err != nil {
			return true, err
		}
		log.Printf("SFU subscribe ok (room=%s client=%s target=%s)", c.RoomID, c.ClientID, target)
		return true, nil

	case "sfu-unsubscribe":
		target, err := extractTargetClientID(msg.Payload)
		if err != nil {
			return true, err
		}
		if _, err := h.SFUClient.Unsubscribe(c.RoomID, c.ClientID, target); err != nil {
			return true, err
		}
		log.Printf("SFU unsubscribe ok (room=%s client=%s target=%s)", c.RoomID, c.ClientID, target)
		return true, nil
	}

	return false, nil
}

// sendErrorToClient sends a server-originated error event to a client over WS.
func (h *Handler) sendErrorToClient(c *Client, origType, errMsg string) {
	errReply := &WSMessage{
		Type: "sfu-error",
		From: "server",
		To:   c.ClientID,
		Payload: map[string]string{
			"originalType": origType,
			"error":        errMsg,
		},
	}
	out, err := SerializeWSMessage(errReply)
	if err != nil {
		log.Printf("sendErrorToClient: serialize: %v", err)
		return
	}
	h.Hub.SendToClient(c.RoomID, c.ClientID, out)
}

// --- payload extraction helpers ---

// extractSDP converts msg.Payload into an sfu.SDPPayload.
// Payload is expected to be {"type": "offer"|"answer", "sdp": "v=0..."}.
func extractSDP(payload interface{}) (sfu.SDPPayload, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return sfu.SDPPayload{}, err
	}
	var sdp sfu.SDPPayload
	if err := json.Unmarshal(b, &sdp); err != nil {
		return sfu.SDPPayload{}, err
	}
	return sdp, nil
}

// extractICECandidate converts msg.Payload into an sfu.ICECandidate.
func extractICECandidate(payload interface{}) (sfu.ICECandidate, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return sfu.ICECandidate{}, err
	}
	var c sfu.ICECandidate
	if err := json.Unmarshal(b, &c); err != nil {
		return sfu.ICECandidate{}, err
	}
	return c, nil
}

// extractTargetClientID reads the "targetClientId" field from msg.Payload.
func extractTargetClientID(payload interface{}) (string, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	var p struct {
		TargetClientID string `json:"targetClientId"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return "", err
	}
	if p.TargetClientID == "" {
		return "", &missingFieldError{"targetClientId"}
	}
	return p.TargetClientID, nil
}

type missingFieldError struct{ field string }

func (e *missingFieldError) Error() string {
	return "missing required field: " + e.field
}

// pushPendingOffers checks every other client already in the room for a
// pending SFU offer (created because a new publisher joined) and sends it
// to them over WebSocket so they can renegotiate and receive the new tracks.
//
// Called in a goroutine after a successful sfu-join.
func (h *Handler) pushPendingOffers(roomID, newClientID string) {
	clients, err := h.Storage.GetRoomClients(roomID)
	if err != nil {
		log.Printf("pushPendingOffers: get room clients (room=%s): %v", roomID, err)
		return
	}

	for _, ci := range clients {
		// Skip the client that just joined — they are the publisher.
		if ci.ClientID == newClientID {
			continue
		}

		result, err := h.SFUClient.PendingOffer(roomID, ci.ClientID)
		if err != nil {
			log.Printf("pushPendingOffers: pending-offer (room=%s client=%s): %v", roomID, ci.ClientID, err)
			continue
		}
		if !result.HasOffer {
			continue
		}

		msg := &WSMessage{
			Type:    "sfu-offer",
			From:    "server",
			To:      ci.ClientID,
			Payload: result.SDP,
		}
		out, err := SerializeWSMessage(msg)
		if err != nil {
			log.Printf("pushPendingOffers: serialize (client=%s): %v", ci.ClientID, err)
			continue
		}
		if !h.Hub.SendToClient(roomID, ci.ClientID, out) {
			log.Printf("pushPendingOffers: client %s not connected, skipping", ci.ClientID)
		} else {
			log.Printf("pushPendingOffers: sent sfu-offer to %s (room=%s)", ci.ClientID, roomID)
		}
	}
}
