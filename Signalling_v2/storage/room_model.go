package storage

import "time"

// RoomModel represents the rooms table in PostgreSQL
type RoomModel struct {
	RoomID              string    `gorm:"primaryKey;type:varchar(255)"`
	HostID              string    `gorm:"type:varchar(255)"`
	CreatedAt           time.Time `gorm:"autoCreateTime"`
	Status              string    `gorm:"type:varchar(50);default:'active'"`
	CurrentScreenSharer string    `gorm:"type:varchar(255);default:null"` // optional: clientId currently sharing screen
}

// TableName specifies the table name for RoomModel
func (RoomModel) TableName() string {
	return "rooms"
}
