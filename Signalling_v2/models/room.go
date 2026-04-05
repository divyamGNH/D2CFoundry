package models

import "time"

// Room represents a virtual space where clients exchange signaling data
type Room struct {
	RoomID              string    `json:"roomId"`
	HostID              string    `json:"hostId"`
	CreatedAt           time.Time `json:"createdAt"`
	Status              string    `json:"status"`               // "active", "closed"
	CurrentScreenSharer string    `json:"currentScreenSharer"`  // clientId of current screen sharer (empty if none)
}

// RoomView represents the view of a room with its clients
type RoomView struct {
	RoomID  string       `json:"roomId"`
	HostID  string       `json:"hostId"`
	Clients []ClientInfo `json:"clients"`
}

// ClientInfo represents basic client information in room view
type ClientInfo struct {
	ClientID  string `json:"clientId"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}
