package storage

import (
	"encoding/json"
	"time"
)

// MessageModel represents the messages table in PostgreSQL
type MessageModel struct {
	MessageID    string          `gorm:"primaryKey;type:varchar(255)"`
	RoomID       string          `gorm:"type:varchar(255);index"`
	FromClientID string          `gorm:"type:varchar(255);index"`
	ToClientID   string          `gorm:"type:varchar(255);index"`
	Type         string          `gorm:"type:varchar(50)"`
	Payload      json.RawMessage `gorm:"type:jsonb"`
	Timestamp    time.Time       `gorm:"autoCreateTime"`
	Delivered    bool            `gorm:"default:false;index"`
}

// TableName specifies the table name for MessageModel
func (MessageModel) TableName() string {
	return "messages"
}
