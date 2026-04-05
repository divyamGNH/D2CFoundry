package models

import "time"

// Client represents a peer connected to a room
type Client struct {
	ClientID  string    `json:"clientId"`
	UserID    string    `json:"userId"`
	RoomID    string    `json:"roomId"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatarUrl,omitempty"`
	JoinedAt  time.Time `json:"joinedAt"`
	IsAlive   bool      `json:"isAlive"`
}