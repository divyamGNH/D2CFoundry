package models

// CreateRoomRequest represents the request body for creating a room
type CreateRoomRequest struct {
	Name string `json:"name"` // Name of the host client
}

// CreateRoomResponse represents the response when creating a room
type CreateRoomResponse struct {
	RoomID   string `json:"roomId"`
	ClientID string `json:"clientId"`
}

// JoinRoomRequest represents the request body for joining a room
type JoinRoomRequest struct {
	Name string `json:"name"` // Name of the client joining
}

// JoinRoomResponse represents the response when joining a room
type JoinRoomResponse struct {
	RoomID   string `json:"roomId"`
	ClientID string `json:"clientId"`
}

// Legacy HTTP SDP/ICE request types were used for /sdp and /ice endpoints.
// Those endpoints are not used in signalling_v2 (WebSocket-only for SDP/ICE),
// so the types have been removed to avoid confusion.
