package models

import "time"

// MessageType represents the type of signaling message
type MessageType string

const (
	MessageTypeOffer  MessageType = "offer"
	MessageTypeAnswer MessageType = "answer"
	MessageTypeICE    MessageType = "ice"
	MessageTypeJoin   MessageType = "join"
)

// Message represents signaling metadata (SDP, ICE, join/leave)
type Message struct {
	MessageID    string      `json:"messageId"`
	RoomID       string      `json:"roomId"`
	FromClientID string      `json:"fromClientId"`
	ToClientID   string      `json:"toClientId"`
	Type         MessageType `json:"type"`
	Payload      interface{} `json:"payload"` // Can be string or object
	Timestamp    time.Time   `json:"timestamp"`
	Delivered    bool        `json:"delivered"`
}

// SignalRequest represents the request body for sending a custom message
type SignalRequest struct {
	To      string      `json:"to"`      // targetClientId
	Type    MessageType `json:"type"`    // Any custom message type (e.g., "text", "notification", "custom")
	Payload interface{} `json:"payload"` // string or object - any custom data
}
